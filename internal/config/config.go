package config

import (
	"os"
	"path/filepath"

	"monochrome-cli/internal/model"
)

const AppName = "monochrome-cli"

// Config holds persisted user preferences.
type Config struct {
	ActiveInstance string               `json:"active_instance"`
	Instances      []model.Instance     `json:"instances"`
	SessionToken   string               `json:"session_token,omitempty"`
	SessionExpires int64                `json:"session_expires,omitempty"` // Unix seconds
	Quality        model.Quality        `json:"quality"`
	Volume         int                  `json:"volume"`
	VisualizerMode model.VisualizerMode `json:"visualizer_mode"`
	VisualizerFPS  int                  `json:"visualizer_fps"`
	DownloadDir    string               `json:"download_dir"`
}

// DefaultInstances returns the official Monochrome v2 API endpoint.
// Users can probe instances or add custom HiFi API endpoints in Settings (Dev Mode).
func DefaultInstances() []model.Instance {
	return []model.Instance{
		{Name: "Monochrome v2", URL: "https://apiv2.monochrome.st"},
	}
}

// Default returns the default application configuration.
func Default() Config {
	instances := DefaultInstances()
	return Config{
		ActiveInstance: instances[0].URL,
		Instances:      instances,
		Quality:        model.QualityLossless,
		Volume:         80,
		VisualizerMode: model.VizBars,
		VisualizerFPS:  30,
		DownloadDir:    DefaultDownloadDir(),
	}
}

// Dir resolves the platform-appropriate configuration directory.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, AppName), nil
}

// DefaultDownloadDir returns the default music download directory.
func DefaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "downloads"
	}
	return filepath.Join(home, "Music", "monochrome")
}

// Normalize fills in missing defaults after loading from disk.
func (c *Config) Normalize() {
	if len(c.Instances) == 0 {
		c.Instances = DefaultInstances()
	}
	if c.ActiveInstance == "" {
		c.ActiveInstance = c.Instances[0].URL
	}
	if c.Quality == "" {
		c.Quality = model.QualityLossless
	}
	if c.Volume <= 0 || c.Volume > 100 {
		c.Volume = 80
	}
	if c.VisualizerMode == "" {
		c.VisualizerMode = model.VizBars
	}
	if c.VisualizerFPS < 10 || c.VisualizerFPS > 60 {
		c.VisualizerFPS = 30
	}
	if c.DownloadDir == "" {
		c.DownloadDir = DefaultDownloadDir()
	}
}
