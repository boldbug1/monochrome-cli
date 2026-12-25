package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"monochrome-cli/internal/api"
	"monochrome-cli/internal/download"
	"monochrome-cli/internal/lyrics"
	"monochrome-cli/internal/model"
	"monochrome-cli/internal/player"
	"monochrome-cli/internal/sessionbridge"
	"monochrome-cli/internal/storage"
	"monochrome-cli/internal/tui"
)

const version = "0.1.0"

func main() {
	showVersion := flag.Bool("version", false, "Print version and exit")
	instanceOverride := flag.String("instance", "", "Override active HiFi API instance URL")
	qualityOverride := flag.String("quality", "", "Override audio quality (HI_RES_LOSSLESS, LOSSLESS, HIGH)")
	noViz := flag.Bool("no-viz", false, "Disable ffmpeg PCM FFT visualizer tap")
	flag.Parse()

	if *showVersion {
		fmt.Printf("monochrome-cli %s\n", version)
		return
	}

	store, err := storage.New("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "monochrome-cli: storage init failed: %v\n", err)
		os.Exit(1)
	}

	cfg := store.Config()
	if *instanceOverride != "" {
		cfg.ActiveInstance = *instanceOverride
	}
	if *qualityOverride != "" {
		cfg.Quality = model.Quality(*qualityOverride)
	}

	apiClient := api.NewClient(cfg.ActiveInstance, cfg.Instances)
	apiClient.SetSessionToken(cfg.SessionToken)
	lyricsClient := lyrics.NewClient()
	dlManager := download.NewManager(apiClient, cfg.DownloadDir, 2)
	defer dlManager.Close()

	ctrl := player.NewController(apiClient, lyricsClient, store, !*noViz)
	if err := ctrl.InitMPV(); err != nil {
		fmt.Fprintf(os.Stderr, "monochrome-cli warning: mpv unavailable (%v)\n", err)
		fmt.Fprintln(os.Stderr, "Install mpv to enable audio playback.")
	}
	defer ctrl.Close()

	app := tui.NewApp(apiClient, store, ctrl, dlManager)
	prog := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())

	bridge := sessionbridge.New(
		sessionbridge.DefaultAddr,
		func(u sessionbridge.SessionUpdate) {
			c := store.Config()
			c.SessionToken = u.Session
			c.SessionExpires = u.Expires
			_ = store.SaveConfig(c)
			apiClient.SetSessionToken(u.Session)
			ctrl.RetryIfSessionBlocked()
			prog.Send(tui.SessionSyncedMsg{Expires: u.Expires})
		},
		func() (bool, int64) {
			c := store.Config()
			return c.SessionToken != "", c.SessionExpires
		},
	)
	_ = bridge.Start()
	defer bridge.Close()
	app.SetBridgeStateProvider(bridge.State)

	// Ensure clean subprocess shutdown on termination signals.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		_ = bridge.Close()
		ctrl.Close()
		dlManager.Close()
		os.Exit(0)
	}()

	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "monochrome-cli: %v\n", err)
		os.Exit(1)
	}
}
