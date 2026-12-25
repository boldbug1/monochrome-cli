package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"monochrome-cli/internal/api"
	"monochrome-cli/internal/download"
	"monochrome-cli/internal/model"
	"monochrome-cli/internal/player"
	"monochrome-cli/internal/storage"
)

type viewTab int

const (
	tabSearch viewTab = iota
	tabPlaylists
	tabQueue
	tabVisualizer
	tabLyrics
	tabSettings
)

var tabLabels = []string{"1 Search", "2 Playlists", "3 Queue", "4 Viz", "5 Lyrics", "6 Settings"}

type tickMsg time.Time

type searchResultMsg struct {
	tracks  []model.Track
	albums  []model.Album
	artists []model.Artist
	cat     searchCategory
	err     error
}

type albumDetailMsg struct {
	album *model.Album
	err   error
}

type artistDetailMsg struct {
	artist *model.Artist
	err    error
}

type probeResultMsg struct {
	instances []model.Instance
}

type statusMsg string

// SessionSyncedMsg is sent when the browser companion extension delivers a fresh session.
type SessionSyncedMsg struct {
	Expires int64
}

// App is the root Bubble Tea model for monochrome-cli.
type App struct {
	width  int
	height int

	api         *api.Client
	store       *storage.Store
	player      *player.Controller
	dl          *download.Manager
	bridgeState func() (running bool, addr string, lastErr string)

	tab     viewTab
	vizMode model.VisualizerMode
	vizFPS  int
	status  string

	// Modal state
	modal         modalKind
	inputPurpose  textInputPurpose
	modalTargetID string
	modalInput    textinput.Model
	modalCursor   int
	pendingTrack  *model.Track

	// Search state
	searchInput   textinput.Model
	searchFocused bool
	searchCat     searchCategory
	searchLoading bool
	searchErr     string
	searchTracks  []model.Track
	searchAlbums  []model.Album
	searchArtists []model.Artist
	searchCursor  int
	drillAlbum    *model.Album
	drillArtist   *model.Artist
	drillCursor   int

	// Playlists state
	plFocusRight bool
	plCursor     int
	plTrackCur   int

	// Queue state
	queueCursor int

	// Lyrics sync offset (per current track)
	lyricOffset  time.Duration
	lyricTrackID string

	// Settings state
	settingsSection int // 0=instances, 1=quality, 2=downloads
	instCursor      int
	qualCursor      int
	probing         bool
	dlCursor        int
}

// NewApp constructs the root TUI model.
func NewApp(apiClient *api.Client, store *storage.Store, ctrl *player.Controller, dl *download.Manager) *App {
	cfg := store.Config()

	si := textinput.New()
	si.Placeholder = "Search tracks, albums, artists..."
	si.CharLimit = 120
	si.Width = 48
	si.Prompt = "/ "
	si.PromptStyle = styleBold
	si.TextStyle = styleText

	mi := textinput.New()
	mi.CharLimit = 200
	mi.Width = 46
	mi.Prompt = "> "
	mi.PromptStyle = styleBold
	mi.TextStyle = styleText

	qualIdx := 0
	for i, q := range model.AllQualities() {
		if q == cfg.Quality {
			qualIdx = i
			break
		}
	}

	return &App{
		api:         apiClient,
		store:       store,
		player:      ctrl,
		dl:          dl,
		tab:         tabSearch,
		vizMode:     cfg.VisualizerMode,
		vizFPS:      cfg.VisualizerFPS,
		searchInput: si,
		modalInput:  mi,
		qualCursor:  qualIdx,
		width:       100,
		height:      30,
	}
}

// SetBridgeStateProvider registers a callback returning localhost bridge status.
func (a *App) SetBridgeStateProvider(fn func() (running bool, addr string, lastErr string)) {
	a.bridgeState = fn
}

func (a *App) Init() tea.Cmd {
	return a.tickCmd()
}

func (a *App) tickCmd() tea.Cmd {
	fps := a.vizFPS
	if fps < 10 {
		fps = 30
	}
	interval := time.Second / time.Duration(fps)
	if a.tab != tabVisualizer {
		interval = 120 * time.Millisecond
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = m.Width
		a.height = m.Height
		a.searchInput.Width = max(20, m.Width-30)
		return a, nil

	case tickMsg:
		return a, a.tickCmd()

	case statusMsg:
		a.status = string(m)
		return a, nil

	case SessionSyncedMsg:
		a.status = "Session synced automatically (" + formatSessionStatus("ok", m.Expires) + ")"
		return a, nil

	case searchResultMsg:
		a.searchLoading = false
		if m.err != nil {
			a.searchErr = m.err.Error()
			return a, nil
		}
		a.searchErr = ""
		a.searchCursor = 0
		a.drillAlbum = nil
		a.drillArtist = nil
		switch m.cat {
		case catTracks:
			a.searchTracks = m.tracks
		case catAlbums:
			a.searchAlbums = m.albums
		case catArtists:
			a.searchArtists = m.artists
		}
		return a, nil

	case albumDetailMsg:
		a.searchLoading = false
		if m.err != nil {
			a.searchErr = m.err.Error()
			return a, nil
		}
		a.drillAlbum = m.album
		a.drillCursor = 0
		return a, nil

	case artistDetailMsg:
		a.searchLoading = false
		if m.err != nil {
			a.searchErr = m.err.Error()
			return a, nil
		}
		a.drillArtist = m.artist
		a.drillCursor = 0
		return a, nil

	case probeResultMsg:
		a.probing = false
		cfg := a.store.Config()
		cfg.Instances = m.instances
		_ = a.store.SaveConfig(cfg)
		a.api.SetInstances(m.instances)
		a.status = "Instance probe complete"
		return a, nil

	case tea.KeyMsg:
		return a.handleKey(m)
	}

	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		return a, tea.Quit
	}

	// Modal key routing first.
	if a.modal != modalNone {
		return a.handleModalKey(msg)
	}

	// Search input typing mode.
	if a.tab == tabSearch && a.searchFocused {
		switch key {
		case "esc":
			a.searchFocused = false
			a.searchInput.Blur()
			return a, nil
		case "enter":
			a.searchFocused = false
			a.searchInput.Blur()
			return a, a.runSearchCmd()
		default:
			var cmd tea.Cmd
			a.searchInput, cmd = a.searchInput.Update(msg)
			return a, cmd
		}
	}

	// Global shortcuts.
	switch key {
	case "Q":
		return a, tea.Quit
	case "?":
		a.modal = modalHelp
		return a, nil
	case "1":
		a.tab = tabSearch
		return a, nil
	case "2":
		a.tab = tabPlaylists
		return a, nil
	case "3":
		a.tab = tabQueue
		return a, nil
	case "4":
		a.tab = tabVisualizer
		return a, nil
	case "5":
		a.tab = tabLyrics
		return a, nil
	case "6":
		a.tab = tabSettings
		return a, nil
	case "tab":
		a.tab = (a.tab + 1) % 6
		return a, nil
	case "shift+tab":
		a.tab = (a.tab + 5) % 6
		return a, nil
	case "/":
		a.tab = tabSearch
		a.searchFocused = true
		a.searchInput.Focus()
		return a, nil
	case " ":
		a.player.TogglePause()
		return a, nil
	case "n":
		a.player.Next(false)
		return a, nil
	case "p":
		if a.tab == tabSettings {
			return a, a.probeInstancesCmd()
		}
		a.player.Prev()
		return a, nil
	case "left", "h":
		if a.tab == tabPlaylists && a.plFocusRight {
			a.plFocusRight = false
			return a, nil
		}
		a.player.SeekRelative(-5)
		return a, nil
	case "right", "l":
		if a.tab == tabPlaylists && !a.plFocusRight {
			a.plFocusRight = true
			return a, nil
		}
		a.player.SeekRelative(5)
		return a, nil
	case "-", "_":
		a.player.AdjustVolume(-5)
		return a, nil
	case "+", "=":
		a.player.AdjustVolume(5)
		return a, nil
	case "m":
		a.player.ToggleMute()
		return a, nil
	case "s":
		a.player.ToggleShuffle()
		return a, nil
	case "r":
		a.player.CycleRepeat()
		return a, nil
	case "v":
		a.vizMode = model.NextVisualizerMode(a.vizMode)
		cfg := a.store.Config()
		cfg.VisualizerMode = a.vizMode
		_ = a.store.SaveConfig(cfg)
		a.status = fmt.Sprintf("Visualizer: %s", a.vizMode)
		return a, nil
	}

	// View-specific keys.
	switch a.tab {
	case tabSearch:
		return a.handleSearchKey(key)
	case tabPlaylists:
		return a.handlePlaylistKey(key)
	case tabQueue:
		return a.handleQueueKey(key)
	case tabLyrics:
		return a.handleLyricsKey(key)
	case tabSettings:
		return a.handleSettingsKey(key)
	}
	return a, nil
}

func (a *App) handleModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch a.modal {
	case modalHelp:
		if key == "esc" || key == "?" || key == "enter" || key == "q" {
			a.modal = modalNone
		}
		return a, nil

	case modalTextInput:
		switch key {
		case "esc":
			a.modal = modalNone
			a.modalInput.Blur()
			return a, nil
		case "enter":
			val := strings.TrimSpace(a.modalInput.Value())
			a.modal = modalNone
			a.modalInput.Blur()
			return a, a.commitTextModal(val)
		default:
			var cmd tea.Cmd
			a.modalInput, cmd = a.modalInput.Update(msg)
			return a, cmd
		}

	case modalAddToPlaylist:
		playlists := a.store.Playlists()
		maxIdx := len(playlists)
		switch key {
		case "esc":
			a.modal = modalNone
			a.pendingTrack = nil
		case "up", "k":
			if a.modalCursor > 0 {
				a.modalCursor--
			}
		case "down", "j":
			if a.modalCursor < maxIdx {
				a.modalCursor++
			}
		case "enter":
			if a.pendingTrack == nil {
				a.modal = modalNone
				return a, nil
			}
			if a.modalCursor == 0 {
				a.openTextModal(purposeCreatePlaylistAndAdd, "", "Playlist name", "")
				return a, nil
			}
			pl := playlists[a.modalCursor-1]
			if err := a.store.AddTrack(pl.ID, *a.pendingTrack); err != nil {
				a.status = "Error: " + err.Error()
			} else {
				a.status = fmt.Sprintf("Added to %s", pl.Name)
			}
			a.pendingTrack = nil
			a.modal = modalNone
		}
		return a, nil
	}
	return a, nil
}

func (a *App) commitTextModal(val string) tea.Cmd {
	if val == "" {
		return nil
	}
	switch a.inputPurpose {
	case purposeCreatePlaylist:
		if _, err := a.store.CreatePlaylist(val, ""); err != nil {
			a.status = "Error: " + err.Error()
		} else {
			a.status = fmt.Sprintf("Created playlist: %s", val)
		}
	case purposeCreatePlaylistAndAdd:
		pl, err := a.store.CreatePlaylist(val, "")
		if err != nil {
			a.status = "Error: " + err.Error()
			a.pendingTrack = nil
			return nil
		}
		if a.pendingTrack != nil {
			_ = a.store.AddTrack(pl.ID, *a.pendingTrack)
			a.status = fmt.Sprintf("Created %s and added track", pl.Name)
			a.pendingTrack = nil
		}
	case purposeRenamePlaylist:
		if err := a.store.RenamePlaylist(a.modalTargetID, val); err != nil {
			a.status = "Error: " + err.Error()
		} else {
			a.status = fmt.Sprintf("Renamed playlist to %s", val)
		}
	case purposeAddInstance:
		u := strings.TrimRight(val, "/")
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			u = "https://" + u
		}
		cfg := a.store.Config()
		cfg.Instances = append(cfg.Instances, model.Instance{
			Name:   "Custom",
			URL:    u,
			Custom: true,
		})
		cfg.ActiveInstance = u
		_ = a.store.SaveConfig(cfg)
		a.api.SetInstances(cfg.Instances)
		a.api.SetActiveURL(u)
		a.status = "Added custom instance: " + u
	case purposeSetDownloadDir:
		cfg := a.store.Config()
		cfg.DownloadDir = val
		_ = a.store.SaveConfig(cfg)
		a.dl.SetDir(val)
		a.status = "Download directory: " + val
	case purposeSetSessionToken:
		tok, exp := api.ParseSessionInput(val)
		cfg := a.store.Config()
		cfg.SessionToken = tok
		cfg.SessionExpires = exp
		_ = a.store.SaveConfig(cfg)
		a.api.SetSessionToken(tok)
		if tok == "" {
			a.status = "Playback session token cleared"
		} else {
			a.status = "Playback session token saved"
			a.player.RetryIfSessionBlocked()
		}
	}
	return nil
}

func (a *App) View() string {
	if a.width <= 0 || a.height <= 0 {
		return ""
	}
	header := a.renderHeader()
	footer := a.renderFooter()
	bodyHeight := a.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyHeight < 3 {
		bodyHeight = 3
	}

	var body string
	switch a.tab {
	case tabSearch:
		body = a.renderSearchView(bodyHeight)
	case tabPlaylists:
		body = a.renderPlaylistsView(bodyHeight)
	case tabQueue:
		body = a.renderQueueView(bodyHeight)
	case tabVisualizer:
		body = a.renderVisualizerView(bodyHeight)
	case tabLyrics:
		body = a.renderLyricsView(bodyHeight)
	case tabSettings:
		body = a.renderSettingsView(bodyHeight)
	}

	// Pad body vertically so footer stays pinned at the bottom.
	bodyLines := strings.Split(body, "\n")
	if len(bodyLines) > bodyHeight {
		bodyLines = bodyLines[:bodyHeight]
	}
	for len(bodyLines) < bodyHeight {
		bodyLines = append(bodyLines, "")
	}
	page := header + "\n" + strings.Join(bodyLines, "\n") + "\n" + footer

	if a.modal != modalNone {
		return overlayCenter(page, a.renderModal(), a.width, a.height)
	}
	return page
}

func (a *App) renderHeader() string {
	var tabs []string
	tabs = append(tabs, styleBrand.Render("MONOCHROME"))
	for i, lbl := range tabLabels {
		if viewTab(i) == a.tab {
			tabs = append(tabs, styleTabActive.Render(lbl))
		} else {
			tabs = append(tabs, styleTab.Render(lbl))
		}
	}
	row := strings.Join(tabs, " ")
	if a.status != "" && a.width > 92 {
		right := styleDim.Render(truncate(a.status, a.width-lipgloss.Width(row)-2))
		gap := a.width - lipgloss.Width(row) - lipgloss.Width(right)
		if gap > 1 {
			row += strings.Repeat(" ", gap) + right
		}
	}
	return row + "\n" + hline(a.width)
}

func (a *App) renderFooter() string {
	snap := a.player.Snapshot()

	// Pure monochrome ASCII/Unicode glyphs (no colorful emoji rendering on Windows).
	icon := "▪"
	if snap.Buffering {
		icon = "…"
	} else if snap.Playing {
		icon = "▶"
	} else if snap.Paused {
		icon = "||"
	}

	title := "Nothing playing"
	artist := ""
	if snap.CurrentTrack != nil {
		title = snap.CurrentTrack.Title
		artist = snap.CurrentTrack.Artist
	}

	var rightTags []string
	if snap.Shuffle {
		rightTags = append(rightTags, "SHF")
	}
	if snap.Repeat != model.RepeatOff {
		rightTags = append(rightTags, strings.ToUpper(string(snap.Repeat)))
	}
	if snap.CurrentTrack != nil {
		rightTags = append(rightTags, snap.Quality.Label())
	}
	tagStr := styleDim.Render(strings.Join(rightTags, " · "))

	leftText := styleBold.Render(icon) + "  " + styleText.Render(title)
	if artist != "" {
		leftText += styleMuted.Render(" — " + artist)
	}
	if snap.Error != "" {
		leftText = styleText.Render("ERR  " + truncate(snap.Error, max(16, a.width-8)))
	}

	maxLeft := a.width - lipgloss.Width(tagStr) - 4
	if lipgloss.Width(leftText) > maxLeft && snap.Error == "" {
		plain := title
		if artist != "" {
			plain += " — " + artist
		}
		leftText = styleBold.Render(icon) + "  " + styleText.Render(truncate(plain, max(10, maxLeft-4)))
	}

	gap1 := a.width - lipgloss.Width(leftText) - lipgloss.Width(tagStr) - 3
	if gap1 < 1 {
		gap1 = 1
	}
	line1 := " " + leftText + strings.Repeat(" ", gap1) + tagStr

	posStr := formatDuration(snap.Position)
	durStr := formatDuration(snap.Duration)
	volStr := fmt.Sprintf("%3d%%", snap.Volume)
	if snap.Muted {
		volStr = "MUTE"
	}

	barWidth := a.width - len(posStr) - len(durStr) - len(volStr) - 10
	if barWidth < 10 {
		barWidth = 10
	}
	line2 := fmt.Sprintf(" %s  %s  %s   %s",
		styleDim.Render(posStr),
		renderProgressBar(snap.Position, snap.Duration, barWidth),
		styleDim.Render(durStr),
		styleMuted.Render(volStr),
	)

	return hline(a.width) + "\n" + line1 + "\n" + line2
}
