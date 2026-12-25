package download

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"monochrome-cli/internal/api"
	"monochrome-cli/internal/model"
)

var invalidFileChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// Manager runs a bounded pool of track downloads using ffmpeg with metadata tagging.
type Manager struct {
	mu      sync.Mutex
	api     *api.Client
	dir     string
	jobs    []model.DownloadJob
	queueCh chan string
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// NewManager creates a download manager with the given concurrency (defaults to 2).
func NewManager(apiClient *api.Client, downloadDir string, workers int) *Manager {
	if workers <= 0 {
		workers = 2
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		api:     apiClient,
		dir:     downloadDir,
		queueCh: make(chan string, 128),
		ctx:     ctx,
		cancel:  cancel,
	}
	for i := 0; i < workers; i++ {
		m.wg.Add(1)
		go m.worker()
	}
	return m
}

// SetDir updates the output directory for future downloads.
func (m *Manager) SetDir(dir string) {
	m.mu.Lock()
	m.dir = dir
	m.mu.Unlock()
}

// Dir returns the current download directory.
func (m *Manager) Dir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dir
}

// Enqueue adds a track download job and returns its ID.
func (m *Manager) Enqueue(track model.Track, quality model.Quality) string {
	id := newJobID()
	job := model.DownloadJob{
		ID:        id,
		Track:     track,
		Quality:   quality,
		Status:    model.DownloadPending,
		CreatedAt: time.Now(),
	}
	m.mu.Lock()
	m.jobs = append([]model.DownloadJob{job}, m.jobs...)
	if len(m.jobs) > 50 {
		m.jobs = m.jobs[:50]
	}
	m.mu.Unlock()

	select {
	case m.queueCh <- id:
	default:
	}
	return id
}

// Jobs returns a copy of all tracked download jobs.
func (m *Manager) Jobs() []model.DownloadJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.DownloadJob, len(m.jobs))
	copy(out, m.jobs)
	return out
}

// Close cancels active downloads and waits for workers to exit.
func (m *Manager) Close() {
	m.cancel()
	m.wg.Wait()
}

func (m *Manager) worker() {
	defer m.wg.Done()
	for {
		select {
		case <-m.ctx.Done():
			return
		case id := <-m.queueCh:
			m.runJob(id)
		}
	}
}

func (m *Manager) runJob(id string) {
	m.mu.Lock()
	idx := m.findLocked(id)
	if idx < 0 {
		m.mu.Unlock()
		return
	}
	m.jobs[idx].Status = model.DownloadRunning
	track := m.jobs[idx].Track
	quality := m.jobs[idx].Quality
	baseDir := m.dir
	m.mu.Unlock()

	outPath, err := m.executeDownload(id, track, quality, baseDir)
	m.mu.Lock()
	if i := m.findLocked(id); i >= 0 {
		if err != nil {
			m.jobs[i].Status = model.DownloadFailed
			m.jobs[i].Error = err.Error()
		} else {
			m.jobs[i].Status = model.DownloadDone
			m.jobs[i].Progress = 1.0
			m.jobs[i].OutputPath = outPath
		}
	}
	m.mu.Unlock()
}

func (m *Manager) executeDownload(jobID string, track model.Track, quality model.Quality, baseDir string) (string, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("ffmpeg not found on PATH")
	}

	src, err := m.api.GetStream(m.ctx, track.ID, quality)
	if err != nil {
		return "", err
	}
	defer src.Cleanup()

	ext := ".flac"
	lowerCodec := strings.ToLower(src.Codec + " " + src.MimeType)
	if strings.Contains(lowerCodec, "mp4a") || strings.Contains(lowerCodec, "aac") || strings.Contains(lowerCodec, "audio/mp4") {
		if !strings.Contains(lowerCodec, "flac") {
			ext = ".m4a"
		}
	}

	artistDir := sanitizeName(firstNonEmpty(track.Artist, "Unknown Artist"))
	albumDir := sanitizeName(firstNonEmpty(track.Album, "Singles"))
	targetDir := filepath.Join(baseDir, artistDir, albumDir)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("create dir: %w", err)
	}

	fileName := sanitizeName(track.Title) + ext
	if track.TrackNumber > 0 {
		fileName = fmt.Sprintf("%02d - %s%s", track.TrackNumber, sanitizeName(track.Title), ext)
	}
	outPath := filepath.Join(targetDir, fileName)

	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-progress", "pipe:1",
		"-nostats",
		"-i", src.URL,
		"-vn",
		"-c:a", "copy",
		"-metadata", "title=" + track.Title,
		"-metadata", "artist=" + track.Artist,
	}
	if track.Album != "" {
		args = append(args, "-metadata", "album="+track.Album)
	}
	if track.TrackNumber > 0 {
		args = append(args, "-metadata", fmt.Sprintf("track=%d", track.TrackNumber))
	}
	if track.Year > 0 {
		args = append(args, "-metadata", fmt.Sprintf("date=%d", track.Year))
	}
	args = append(args, outPath)

	cmd := exec.CommandContext(m.ctx, ffmpegPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}

	totalUs := int64(track.Duration) * 1_000_000
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "out_time_us=") || strings.HasPrefix(line, "out_time_ms=") {
			valStr := strings.TrimSpace(line[strings.Index(line, "=")+1:])
			if us, err := strconv.ParseInt(valStr, 10, 64); err == nil && totalUs > 0 {
				p := float64(us) / float64(totalUs)
				if p > 0.99 {
					p = 0.99
				}
				if p < 0 {
					p = 0
				}
				m.mu.Lock()
				if i := m.findLocked(jobID); i >= 0 {
					m.jobs[i].Progress = p
				}
				m.mu.Unlock()
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		_ = os.Remove(outPath)
		return "", fmt.Errorf("ffmpeg failed: %w", err)
	}
	return outPath, nil
}

func (m *Manager) findLocked(id string) int {
	for i := range m.jobs {
		if m.jobs[i].ID == id {
			return i
		}
	}
	return -1
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(invalidFileChars.ReplaceAllString(s, "_"))
	s = strings.Trim(s, ". ")
	if s == "" {
		return "untitled"
	}
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func newJobID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "dl-" + hex.EncodeToString(b[:])
}
