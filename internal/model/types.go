package model

import "time"

// Quality represents the requested audio streaming quality tier.
type Quality string

const (
	QualityHiRes    Quality = "HI_RES_LOSSLESS"
	QualityLossless Quality = "LOSSLESS"
	QualityHigh     Quality = "HIGH"
)

// AllQualities returns qualities ordered from highest to lowest.
func AllQualities() []Quality {
	return []Quality{QualityHiRes, QualityLossless, QualityHigh}
}

// Label returns a concise display label for a quality tier.
func (q Quality) Label() string {
	switch q {
	case QualityHiRes:
		return "HI-RES"
	case QualityLossless:
		return "LOSSLESS"
	case QualityHigh:
		return "HIGH"
	default:
		return string(q)
	}
}

// VisualizerMode selects how audio is rendered in the visualizer view.
type VisualizerMode string

const (
	VizBars         VisualizerMode = "bars"
	VizMirror       VisualizerMode = "mirror"
	VizOscilloscope VisualizerMode = "oscilloscope"
)

// NextVisualizerMode cycles through available visualizer modes.
func NextVisualizerMode(m VisualizerMode) VisualizerMode {
	switch m {
	case VizBars:
		return VizMirror
	case VizMirror:
		return VizOscilloscope
	default:
		return VizBars
	}
}

// RepeatMode controls queue repeat behavior.
type RepeatMode string

const (
	RepeatOff RepeatMode = "off"
	RepeatAll RepeatMode = "all"
	RepeatOne RepeatMode = "one"
)

// NextRepeatMode cycles repeat modes off -> all -> one -> off.
func NextRepeatMode(m RepeatMode) RepeatMode {
	switch m {
	case RepeatOff:
		return RepeatAll
	case RepeatAll:
		return RepeatOne
	default:
		return RepeatOff
	}
}

// Track holds metadata for a playable track.
type Track struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	ArtistID    string  `json:"artist_id,omitempty"`
	Album       string  `json:"album,omitempty"`
	AlbumID     string  `json:"album_id,omitempty"`
	Duration    int     `json:"duration"` // seconds
	CoverID     string  `json:"cover_id,omitempty"`
	Quality     string  `json:"quality,omitempty"`
	TrackNumber int     `json:"track_number,omitempty"`
	Year        int     `json:"year,omitempty"`
	ISRC        string  `json:"isrc,omitempty"`
}

// Album holds metadata for an album.
type Album struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	ArtistID    string  `json:"artist_id,omitempty"`
	CoverID     string  `json:"cover_id,omitempty"`
	ReleaseDate string  `json:"release_date,omitempty"`
	NumTracks   int     `json:"num_tracks,omitempty"`
	Quality     string  `json:"quality,omitempty"`
	Tracks      []Track `json:"tracks,omitempty"`
}

// Artist holds metadata for an artist.
type Artist struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	PictureID string  `json:"picture_id,omitempty"`
	Albums    []Album `json:"albums,omitempty"`
	TopTracks []Track `json:"top_tracks,omitempty"`
}

// Playlist represents a locally persisted playlist.
type Playlist struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Tracks      []Track   `json:"tracks"`
}

// Instance represents a Monochrome / HiFi API endpoint.
type Instance struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
	Healthy   bool   `json:"healthy,omitempty"`
	Probed    bool   `json:"probed,omitempty"`
	Custom    bool   `json:"custom,omitempty"`
}

// LyricLine represents a single line of synced or plain lyrics.
type LyricLine struct {
	Time time.Duration `json:"time"`
	Text string        `json:"text"`
}

// LyricsResult holds fetched lyrics for a track.
type LyricsResult struct {
	TrackID string      `json:"track_id"`
	Synced  bool        `json:"synced"`
	Lines   []LyricLine `json:"lines"`
	Source  string      `json:"source"`
	Error   string      `json:"error,omitempty"`
}

// DownloadStatus tracks the lifecycle of a download job.
type DownloadStatus string

const (
	DownloadPending DownloadStatus = "pending"
	DownloadRunning DownloadStatus = "running"
	DownloadDone    DownloadStatus = "done"
	DownloadFailed  DownloadStatus = "failed"
)

// DownloadJob represents a queued or active track download.
type DownloadJob struct {
	ID         string         `json:"id"`
	Track      Track          `json:"track"`
	Quality    Quality        `json:"quality"`
	Status     DownloadStatus `json:"status"`
	Progress   float64        `json:"progress"` // 0.0 - 1.0
	OutputPath string         `json:"output_path,omitempty"`
	Error      string         `json:"error,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

// PlayerSnapshot is an immutable view of playback state consumed by the TUI.
type PlayerSnapshot struct {
	CurrentTrack *Track
	QueueIndex   int
	QueueLen     int
	Playing      bool
	Paused       bool
	Buffering    bool
	Position     time.Duration
	Duration     time.Duration
	Volume       int // 0 - 100
	Muted        bool
	Shuffle      bool
	Repeat       RepeatMode
	Quality      Quality
	StreamCodec  string
	ActiveURL    string
	Error        string
	Lyrics       *LyricsResult
}
