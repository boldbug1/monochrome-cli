package player

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"monochrome-cli/internal/api"
	"monochrome-cli/internal/audio"
	"monochrome-cli/internal/lyrics"
	"monochrome-cli/internal/model"
	"monochrome-cli/internal/storage"
)

// Controller coordinates queue state, mpv playback, FFT visualization,
// API stream resolution, LRCLIB lyrics fetching, and playback history.
type Controller struct {
	mu sync.RWMutex

	api      *api.Client
	lyrics   *lyrics.Client
	store    *storage.Store
	queue    *Queue
	mpv      *audio.MPV
	analyzer *audio.Analyzer

	currentSource *api.StreamSource
	currentTrack  *model.Track
	currentLyrics *model.LyricsResult

	playing     bool
	paused      bool
	buffering   bool
	position    time.Duration
	duration    time.Duration
	volume      int
	muted       bool
	quality     model.Quality
	streamCodec    string
	lastErr        string
	sessionBlocked bool
	loadSeq        int64

	onChange func()
}

// NewController builds a playback controller. Call InitMPV to launch mpv.
func NewController(apiClient *api.Client, lyricsClient *lyrics.Client, store *storage.Store, vizEnabled bool) *Controller {
	cfg := store.Config()
	return &Controller{
		api:      apiClient,
		lyrics:   lyricsClient,
		store:    store,
		queue:    NewQueue(),
		analyzer: audio.NewAnalyzer(vizEnabled),
		volume:   cfg.Volume,
		quality:  cfg.Quality,
	}
}

// SetOnChange registers a callback fired on notable state transitions.
func (c *Controller) SetOnChange(fn func()) {
	c.mu.Lock()
	c.onChange = fn
	c.mu.Unlock()
}

func (c *Controller) notify() {
	c.mu.RLock()
	fn := c.onChange
	c.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// Queue exposes the underlying playback queue.
func (c *Controller) Queue() *Queue {
	return c.queue
}

// Analyzer exposes the FFT analyzer for visualizer frames.
func (c *Controller) Analyzer() *audio.Analyzer {
	return c.analyzer
}

// InitMPV launches the mpv IPC subprocess.
func (c *Controller) InitMPV() error {
	mpv, err := audio.NewMPV(audio.MPVEvents{
		OnPosition: func(sec float64) {
			c.mu.Lock()
			c.position = time.Duration(sec * float64(time.Second))
			c.mu.Unlock()
			c.analyzer.UpdatePosition(sec)
		},
		OnDuration: func(sec float64) {
			c.mu.Lock()
			c.duration = time.Duration(sec * float64(time.Second))
			c.mu.Unlock()
		},
		OnPause: func(paused bool) {
			c.mu.Lock()
			c.paused = paused
			c.playing = c.currentTrack != nil && !paused
			c.mu.Unlock()
			c.analyzer.SetPaused(paused)
			c.notify()
		},
		OnVolume: func(vol int) {
			c.mu.Lock()
			c.volume = vol
			c.mu.Unlock()
		},
		OnMute: func(muted bool) {
			c.mu.Lock()
			c.muted = muted
			c.mu.Unlock()
			c.notify()
		},
		OnEOF: func() {
			go c.Next(true)
		},
	})
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.mpv = mpv
	vol := c.volume
	c.mu.Unlock()
	_ = mpv.SetVolume(vol)
	return nil
}

// RetryIfSessionBlocked resumes loading the current track once a fresh session
// token arrives from the browser companion extension (or manual paste).
func (c *Controller) RetryIfSessionBlocked() {
	c.mu.Lock()
	if !c.sessionBlocked || c.currentTrack == nil {
		c.mu.Unlock()
		return
	}
	t := *c.currentTrack
	c.sessionBlocked = false
	c.lastErr = ""
	c.mu.Unlock()
	go c.loadTrack(t)
}

// SetQuality updates the preferred streaming quality tier.
func (c *Controller) SetQuality(q model.Quality) {
	c.mu.Lock()
	c.quality = q
	c.mu.Unlock()
	c.notify()
}

// PlayQueue replaces the queue and starts playing at startIdx.
func (c *Controller) PlayQueue(tracks []model.Track, startIdx int) {
	c.queue.Set(tracks, startIdx)
	if t, ok := c.queue.Current(); ok {
		go c.loadTrack(t)
	}
}

// PlayTrack replaces the queue with a single track and plays it.
func (c *Controller) PlayTrack(track model.Track) {
	c.PlayQueue([]model.Track{track}, 0)
}

// JumpTo jumps to a specific index in the current queue and plays it.
func (c *Controller) JumpTo(idx int) {
	if t, ok := c.queue.Jump(idx); ok {
		go c.loadTrack(t)
	}
}

func (c *Controller) loadTrack(track model.Track) {
	c.mu.Lock()
	c.loadSeq++
	seq := c.loadSeq
	tcopy := track
	c.currentTrack = &tcopy
	c.buffering = true
	c.playing = false
	c.paused = false
	c.position = 0
	c.duration = time.Duration(track.Duration) * time.Second
	c.streamCodec = ""
	c.lastErr = ""
	c.sessionBlocked = false
	c.currentLyrics = nil
	quality := c.quality
	oldSrc := c.currentSource
	c.currentSource = nil
	c.mu.Unlock()

	c.analyzer.Stop()
	if oldSrc != nil {
		oldSrc.Cleanup()
	}
	c.notify()

	// Record history and fetch lyrics in parallel.
	go func() { _ = c.store.RecordHistory(track) }()
	go c.fetchLyrics(seq, track)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	src, err := c.api.GetStream(ctx, track.ID, quality)
	if err != nil {
		c.mu.Lock()
		if c.loadSeq == seq {
			c.buffering = false
			c.sessionBlocked = errors.Is(err, api.ErrSessionRequired)
			if c.sessionBlocked {
				c.lastErr = err.Error()
			} else {
				c.lastErr = fmt.Sprintf("stream error: %v", err)
			}
		}
		c.mu.Unlock()
		c.notify()
		return
	}

	c.mu.Lock()
	if c.loadSeq != seq {
		c.mu.Unlock()
		src.Cleanup()
		return
	}
	mpv := c.mpv
	c.currentSource = src
	c.streamCodec = src.Codec
	c.mu.Unlock()

	if mpv == nil {
		c.mu.Lock()
		c.buffering = false
		c.lastErr = "mpv is not running"
		c.mu.Unlock()
		c.notify()
		return
	}

	if err := mpv.Load(src.URL); err != nil {
		c.mu.Lock()
		if c.loadSeq == seq {
			c.buffering = false
			c.lastErr = fmt.Sprintf("mpv load error: %v", err)
		}
		c.mu.Unlock()
		c.notify()
		return
	}

	c.mu.Lock()
	if c.loadSeq == seq {
		c.buffering = false
		c.playing = true
		c.paused = false
	}
	c.mu.Unlock()

	c.analyzer.Start(src.URL, 0)
	c.notify()
}

func (c *Controller) fetchLyrics(seq int64, track model.Track) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := c.lyrics.Fetch(ctx, track)
	if err != nil {
		res = &model.LyricsResult{
			TrackID: track.ID,
			Source:  "lrclib.net",
			Error:   err.Error(),
		}
	}
	c.mu.Lock()
	if c.loadSeq == seq {
		c.currentLyrics = res
	}
	c.mu.Unlock()
	c.notify()
}

// TogglePause flips play/pause state.
func (c *Controller) TogglePause() {
	c.mu.RLock()
	mpv := c.mpv
	c.mu.RUnlock()
	if mpv != nil {
		_ = mpv.TogglePause()
	}
}

// Next advances to the next track in the queue.
func (c *Controller) Next(autoAdvance bool) {
	if t, ok := c.queue.Next(autoAdvance); ok {
		go c.loadTrack(t)
	} else if autoAdvance {
		c.mu.Lock()
		c.playing = false
		c.paused = false
		c.mu.Unlock()
		c.analyzer.Stop()
		c.notify()
	}
}

// Prev returns to the previous track or restarts if >3s into the track.
func (c *Controller) Prev() {
	c.mu.RLock()
	pos := c.position
	mpv := c.mpv
	c.mu.RUnlock()
	if pos > 3*time.Second && mpv != nil {
		_ = mpv.SeekAbsolute(0)
		return
	}
	if t, ok := c.queue.Prev(); ok {
		go c.loadTrack(t)
	}
}

// SeekRelative seeks forward or backward by seconds.
func (c *Controller) SeekRelative(sec float64) {
	c.mu.RLock()
	mpv := c.mpv
	c.mu.RUnlock()
	if mpv != nil {
		_ = mpv.SeekRelative(sec)
	}
}

// AdjustVolume changes volume by delta percent (clamped 0-100).
func (c *Controller) AdjustVolume(delta int) {
	c.mu.Lock()
	v := c.volume + delta
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	c.volume = v
	mpv := c.mpv
	c.mu.Unlock()
	if mpv != nil {
		_ = mpv.SetVolume(v)
	}
	cfg := c.store.Config()
	cfg.Volume = v
	_ = c.store.SaveConfig(cfg)
	c.notify()
}

// ToggleMute flips mute state.
func (c *Controller) ToggleMute() {
	c.mu.RLock()
	mpv := c.mpv
	c.mu.RUnlock()
	if mpv != nil {
		_ = mpv.ToggleMute()
	}
}

// ToggleShuffle toggles shuffle mode on the queue.
func (c *Controller) ToggleShuffle() {
	c.queue.ToggleShuffle()
	c.notify()
}

// CycleRepeat cycles repeat off -> all -> one -> off.
func (c *Controller) CycleRepeat() {
	c.queue.CycleRepeat()
	c.notify()
}

// Snapshot returns an immutable view of the current playback state.
func (c *Controller) Snapshot() model.PlayerSnapshot {
	tracks, cur, shuf, rep := c.queue.Snapshot()
	c.mu.RLock()
	defer c.mu.RUnlock()
	var t *model.Track
	if c.currentTrack != nil {
		cp := *c.currentTrack
		t = &cp
	}
	return model.PlayerSnapshot{
		CurrentTrack: t,
		QueueIndex:   cur,
		QueueLen:     len(tracks),
		Playing:      c.playing,
		Paused:       c.paused,
		Buffering:    c.buffering,
		Position:     c.position,
		Duration:     c.duration,
		Volume:       c.volume,
		Muted:        c.muted,
		Shuffle:      shuf,
		Repeat:       rep,
		Quality:      c.quality,
		StreamCodec:  c.streamCodec,
		ActiveURL:    c.api.ActiveURL(),
		Error:        c.lastErr,
		Lyrics:       c.currentLyrics,
	}
}

// Close stops FFT, removes temp manifests, and closes mpv cleanly.
func (c *Controller) Close() {
	c.analyzer.Stop()
	c.mu.Lock()
	mpv := c.mpv
	c.mpv = nil
	src := c.currentSource
	c.currentSource = nil
	c.mu.Unlock()
	if src != nil {
		src.Cleanup()
	}
	if mpv != nil {
		_ = mpv.Close()
	}
}
