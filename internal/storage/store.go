package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"monochrome-cli/internal/config"
	"monochrome-cli/internal/model"
)

const (
	configFile    = "config.json"
	playlistsFile = "playlists.json"
	historyFile   = "history.json"
	maxHistory    = 100
)

// Store manages atomic JSON persistence for config, playlists, and history.
type Store struct {
	mu        sync.RWMutex
	dir       string
	cfg       config.Config
	playlists []model.Playlist
	history   []model.Track
}

// New opens or initializes a Store in the given directory.
// If dir is empty, the platform default config directory is used.
func New(dir string) (*Store, error) {
	if dir == "" {
		var err error
		dir, err = config.Dir()
		if err != nil {
			return nil, fmt.Errorf("resolve config dir: %w", err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	s := &Store{
		dir: dir,
		cfg: config.Default(),
	}

	if err := s.loadJSON(configFile, &s.cfg); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load config: %w", err)
	}
	s.cfg.Normalize()

	if err := s.loadJSON(playlistsFile, &s.playlists); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load playlists: %w", err)
	}
	if err := s.loadJSON(historyFile, &s.history); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load history: %w", err)
	}

	return s, nil
}

// Dir returns the backing storage directory.
func (s *Store) Dir() string {
	return s.dir
}

// Config returns a deep copy of the current configuration.
func (s *Store) Config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.cfg
	out.Instances = append([]model.Instance(nil), s.cfg.Instances...)
	return out
}

// SaveConfig persists an updated configuration atomically.
func (s *Store) SaveConfig(cfg config.Config) error {
	cfg.Normalize()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.writeJSON(configFile, cfg); err != nil {
		return err
	}
	s.cfg = cfg
	s.cfg.Instances = append([]model.Instance(nil), cfg.Instances...)
	return nil
}

// Playlists returns a deep copy of all local playlists.
func (s *Store) Playlists() []model.Playlist {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Playlist, len(s.playlists))
	for i, p := range s.playlists {
		p.Tracks = append([]model.Track(nil), p.Tracks...)
		out[i] = p
	}
	return out
}

// CreatePlaylist creates and persists a new empty playlist.
func (s *Store) CreatePlaylist(name, description string) (model.Playlist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.Playlist{}, errors.New("playlist name cannot be empty")
	}
	now := time.Now().UTC()
	pl := model.Playlist{
		ID:          newID(),
		Name:        name,
		Description: strings.TrimSpace(description),
		CreatedAt:   now,
		UpdatedAt:   now,
		Tracks:      []model.Track{},
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.playlists = append(s.playlists, pl)
	if err := s.writeJSON(playlistsFile, s.playlists); err != nil {
		s.playlists = s.playlists[:len(s.playlists)-1]
		return model.Playlist{}, err
	}
	return pl, nil
}

// RenamePlaylist updates a playlist's name and persists it.
func (s *Store) RenamePlaylist(id, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("playlist name cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.findPlaylistLocked(id)
	if idx < 0 {
		return errors.New("playlist not found")
	}
	old := s.playlists[idx]
	s.playlists[idx].Name = newName
	s.playlists[idx].UpdatedAt = time.Now().UTC()
	if err := s.writeJSON(playlistsFile, s.playlists); err != nil {
		s.playlists[idx] = old
		return err
	}
	return nil
}

// DeletePlaylist removes a playlist by ID.
func (s *Store) DeletePlaylist(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.findPlaylistLocked(id)
	if idx < 0 {
		return errors.New("playlist not found")
	}
	backup := append([]model.Playlist(nil), s.playlists...)
	s.playlists = append(s.playlists[:idx], s.playlists[idx+1:]...)
	if err := s.writeJSON(playlistsFile, s.playlists); err != nil {
		s.playlists = backup
		return err
	}
	return nil
}

// AddTrack appends a track to a playlist.
func (s *Store) AddTrack(playlistID string, track model.Track) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.findPlaylistLocked(playlistID)
	if idx < 0 {
		return errors.New("playlist not found")
	}
	backup := append([]model.Track(nil), s.playlists[idx].Tracks...)
	oldUpdated := s.playlists[idx].UpdatedAt
	s.playlists[idx].Tracks = append(s.playlists[idx].Tracks, track)
	s.playlists[idx].UpdatedAt = time.Now().UTC()
	if err := s.writeJSON(playlistsFile, s.playlists); err != nil {
		s.playlists[idx].Tracks = backup
		s.playlists[idx].UpdatedAt = oldUpdated
		return err
	}
	return nil
}

// RemoveTrack deletes the track at trackIdx from a playlist.
func (s *Store) RemoveTrack(playlistID string, trackIdx int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.findPlaylistLocked(playlistID)
	if idx < 0 {
		return errors.New("playlist not found")
	}
	tracks := s.playlists[idx].Tracks
	if trackIdx < 0 || trackIdx >= len(tracks) {
		return errors.New("track index out of range")
	}
	backup := append([]model.Track(nil), tracks...)
	oldUpdated := s.playlists[idx].UpdatedAt
	s.playlists[idx].Tracks = append(tracks[:trackIdx], tracks[trackIdx+1:]...)
	s.playlists[idx].UpdatedAt = time.Now().UTC()
	if err := s.writeJSON(playlistsFile, s.playlists); err != nil {
		s.playlists[idx].Tracks = backup
		s.playlists[idx].UpdatedAt = oldUpdated
		return err
	}
	return nil
}

// MoveTrackUp swaps the track at trackIdx with the one above it.
func (s *Store) MoveTrackUp(playlistID string, trackIdx int) error {
	return s.swapTracks(playlistID, trackIdx, trackIdx-1)
}

// MoveTrackDown swaps the track at trackIdx with the one below it.
func (s *Store) MoveTrackDown(playlistID string, trackIdx int) error {
	return s.swapTracks(playlistID, trackIdx, trackIdx+1)
}

func (s *Store) swapTracks(playlistID string, a, b int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.findPlaylistLocked(playlistID)
	if idx < 0 {
		return errors.New("playlist not found")
	}
	tracks := s.playlists[idx].Tracks
	if a < 0 || a >= len(tracks) || b < 0 || b >= len(tracks) || a == b {
		return nil
	}
	oldUpdated := s.playlists[idx].UpdatedAt
	tracks[a], tracks[b] = tracks[b], tracks[a]
	s.playlists[idx].UpdatedAt = time.Now().UTC()
	if err := s.writeJSON(playlistsFile, s.playlists); err != nil {
		tracks[a], tracks[b] = tracks[b], tracks[a]
		s.playlists[idx].UpdatedAt = oldUpdated
		return err
	}
	return nil
}

// History returns recently played tracks (most recent first).
func (s *Store) History() []model.Track {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Track(nil), s.history...)
}

// RecordHistory prepends a track to playback history, deduplicating by ID.
func (s *Store) RecordHistory(track model.Track) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]model.Track, 0, maxHistory)
	next = append(next, track)
	for _, t := range s.history {
		if t.ID != track.ID {
			next = append(next, t)
		}
		if len(next) >= maxHistory {
			break
		}
	}
	if err := s.writeJSON(historyFile, next); err != nil {
		return err
	}
	s.history = next
	return nil
}

func (s *Store) findPlaylistLocked(id string) int {
	for i := range s.playlists {
		if s.playlists[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Store) loadJSON(name string, dst any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func (s *Store) writeJSON(name string, val any) error {
	data, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.dir, name)
	tmp, err := os.CreateTemp(s.dir, name+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("pl-%d", time.Now().UnixNano())
	}
	return "pl-" + hex.EncodeToString(b[:])
}
