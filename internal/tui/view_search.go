package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"monochrome-cli/internal/model"
)

type searchCategory int

const (
	catTracks searchCategory = iota
	catAlbums
	catArtists
)

var catNames = []string{"Tracks", "Albums", "Artists"}

func (a *App) runSearchCmd() tea.Cmd {
	q := strings.TrimSpace(a.searchInput.Value())
	if q == "" {
		return nil
	}
	cat := a.searchCat
	a.searchLoading = true
	a.searchErr = ""
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		switch cat {
		case catTracks:
			ts, err := a.api.SearchTracks(ctx, q, 50)
			return searchResultMsg{tracks: ts, cat: cat, err: err}
		case catAlbums:
			as, err := a.api.SearchAlbums(ctx, q, 30)
			return searchResultMsg{albums: as, cat: cat, err: err}
		case catArtists:
			ar, err := a.api.SearchArtists(ctx, q, 30)
			return searchResultMsg{artists: ar, cat: cat, err: err}
		}
		return nil
	}
}

func (a *App) loadAlbumCmd(albumID string) tea.Cmd {
	a.searchLoading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		alb, err := a.api.GetAlbum(ctx, albumID)
		return albumDetailMsg{album: alb, err: err}
	}
}

func (a *App) loadArtistCmd(artistID string) tea.Cmd {
	a.searchLoading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		art, err := a.api.GetArtist(ctx, artistID)
		return artistDetailMsg{artist: art, err: err}
	}
}

func (a *App) handleSearchKey(key string) (tea.Model, tea.Cmd) {
	// Drill-down views take precedence.
	if a.drillAlbum != nil {
		n := len(a.drillAlbum.Tracks)
		switch key {
		case "esc":
			a.drillAlbum = nil
		case "up", "k":
			if a.drillCursor > 0 {
				a.drillCursor--
			}
		case "down", "j":
			if a.drillCursor < n-1 {
				a.drillCursor++
			}
		case "enter":
			if n > 0 {
				a.player.PlayQueue(a.drillAlbum.Tracks, a.drillCursor)
			}
		case "e":
			if a.drillCursor < n {
				a.player.Queue().Enqueue(a.drillAlbum.Tracks[a.drillCursor])
				a.status = "Enqueued: " + a.drillAlbum.Tracks[a.drillCursor].Title
			}
		case "E":
			if a.drillCursor < n {
				a.player.Queue().PlayNext(a.drillAlbum.Tracks[a.drillCursor])
				a.status = "Up next: " + a.drillAlbum.Tracks[a.drillCursor].Title
			}
		case "a":
			if a.drillCursor < n {
				a.openAddToPlaylist(a.drillAlbum.Tracks[a.drillCursor])
			}
		case "d":
			if a.drillCursor < n {
				t := a.drillAlbum.Tracks[a.drillCursor]
				a.dl.Enqueue(t, a.player.Snapshot().Quality)
				a.status = "Downloading: " + t.Title
			}
		}
		return a, nil
	}

	if a.drillArtist != nil {
		total := len(a.drillArtist.TopTracks) + len(a.drillArtist.Albums)
		switch key {
		case "esc":
			a.drillArtist = nil
		case "up", "k":
			if a.drillCursor > 0 {
				a.drillCursor--
			}
		case "down", "j":
			if a.drillCursor < total-1 {
				a.drillCursor++
			}
		case "enter":
			nt := len(a.drillArtist.TopTracks)
			if a.drillCursor < nt {
				a.player.PlayQueue(a.drillArtist.TopTracks, a.drillCursor)
			} else if albIdx := a.drillCursor - nt; albIdx >= 0 && albIdx < len(a.drillArtist.Albums) {
				return a, a.loadAlbumCmd(a.drillArtist.Albums[albIdx].ID)
			}
		case "a":
			if a.drillCursor < len(a.drillArtist.TopTracks) {
				a.openAddToPlaylist(a.drillArtist.TopTracks[a.drillCursor])
			}
		case "e":
			if a.drillCursor < len(a.drillArtist.TopTracks) {
				t := a.drillArtist.TopTracks[a.drillCursor]
				a.player.Queue().Enqueue(t)
				a.status = "Enqueued: " + t.Title
			}
		case "d":
			if a.drillCursor < len(a.drillArtist.TopTracks) {
				t := a.drillArtist.TopTracks[a.drillCursor]
				a.dl.Enqueue(t, a.player.Snapshot().Quality)
				a.status = "Downloading: " + t.Title
			}
		}
		return a, nil
	}

	switch key {
	case "[":
		a.searchCat = (a.searchCat + 2) % 3
		a.searchCursor = 0
		if strings.TrimSpace(a.searchInput.Value()) != "" {
			return a, a.runSearchCmd()
		}
	case "]":
		a.searchCat = (a.searchCat + 1) % 3
		a.searchCursor = 0
		if strings.TrimSpace(a.searchInput.Value()) != "" {
			return a, a.runSearchCmd()
		}
	case "up", "k":
		if a.searchCursor > 0 {
			a.searchCursor--
		}
	case "down", "j":
		if a.searchCursor < a.searchResultLen()-1 {
			a.searchCursor++
		}
	case "enter":
		switch a.searchCat {
		case catTracks:
			if len(a.searchTracks) > 0 {
				a.player.PlayQueue(a.searchTracks, a.searchCursor)
			}
		case catAlbums:
			if a.searchCursor < len(a.searchAlbums) {
				return a, a.loadAlbumCmd(a.searchAlbums[a.searchCursor].ID)
			}
		case catArtists:
			if a.searchCursor < len(a.searchArtists) {
				return a, a.loadArtistCmd(a.searchArtists[a.searchCursor].ID)
			}
		}
	case "e":
		if t, ok := a.selectedSearchTrack(); ok {
			a.player.Queue().Enqueue(t)
			a.status = "Enqueued: " + t.Title
		}
	case "E":
		if t, ok := a.selectedSearchTrack(); ok {
			a.player.Queue().PlayNext(t)
			a.status = "Up next: " + t.Title
		}
	case "a":
		if t, ok := a.selectedSearchTrack(); ok {
			a.openAddToPlaylist(t)
		}
	case "d":
		if t, ok := a.selectedSearchTrack(); ok {
			a.dl.Enqueue(t, a.player.Snapshot().Quality)
			a.status = "Downloading: " + t.Title
		}
	}
	return a, nil
}

func (a *App) selectedSearchTrack() (model.Track, bool) {
	if a.searchCat == catTracks && a.searchCursor >= 0 && a.searchCursor < len(a.searchTracks) {
		return a.searchTracks[a.searchCursor], true
	}
	return model.Track{}, false
}

func (a *App) searchResultLen() int {
	switch a.searchCat {
	case catTracks:
		return len(a.searchTracks)
	case catAlbums:
		return len(a.searchAlbums)
	case catArtists:
		return len(a.searchArtists)
	default:
		return 0
	}
}

func (a *App) renderSearchView(height int) string {
	var b strings.Builder

	// Top bar: search input + category pills.
	var pills []string
	for i, name := range catNames {
		if searchCategory(i) == a.searchCat {
			pills = append(pills, stylePill.Render(name))
		} else {
			pills = append(pills, styleMuted.Render(" "+name+" "))
		}
	}
	b.WriteString(" " + a.searchInput.View())
	b.WriteString("\n ")
	b.WriteString(strings.Join(pills, "  ") + "  " + styleDim.Render("[ / ] switch  •  / search  •  Enter play/open  •  a playlist  •  e enqueue  •  d download"))
	b.WriteString("\n" + hline(a.width) + "\n")

	listHeight := height - 3
	if listHeight < 1 {
		listHeight = 1
	}

	if a.searchLoading {
		b.WriteString("\n " + styleMuted.Render("Searching monochrome catalog..."))
		return b.String()
	}
	if a.searchErr != "" {
		b.WriteString("\n " + styleText.Width(max(20, a.width-2)).Render("Error: "+a.searchErr))
		b.WriteString("\n " + styleDim.Render("Tip: switch or probe API instances in Settings (6)."))
		return b.String()
	}

	if a.drillAlbum != nil {
		b.WriteString(" " + styleBold.Render("Album: "+a.drillAlbum.Title) + "  " + styleMuted.Render(a.drillAlbum.Artist) + "  " + styleDim.Render("(Esc back)") + "\n")
		b.WriteString(a.renderTrackTable(a.drillAlbum.Tracks, a.drillCursor, listHeight-1))
		return b.String()
	}

	if a.drillArtist != nil {
		b.WriteString(" " + styleBold.Render("Artist: "+a.drillArtist.Name) + "  " + styleDim.Render("(Esc back)") + "\n")
		var rows []string
		for _, t := range a.drillArtist.TopTracks {
			rows = append(rows, fmt.Sprintf("  ♪ %s  %s  %s", padRight(t.Title, 38), padRight(t.Album, 24), formatSeconds(t.Duration)))
		}
		for _, alb := range a.drillArtist.Albums {
			rows = append(rows, fmt.Sprintf("  ▣ %s  %s", padRight(alb.Title, 44), alb.ReleaseDate))
		}
		b.WriteString(a.renderSimpleList(rows, a.drillCursor, listHeight-1))
		return b.String()
	}

	switch a.searchCat {
	case catTracks:
		if len(a.searchTracks) == 0 {
			b.WriteString("\n " + styleDim.Render("Press / to search tracks on monochrome.st"))
			return b.String()
		}
		b.WriteString(a.renderTrackTable(a.searchTracks, a.searchCursor, listHeight))
	case catAlbums:
		if len(a.searchAlbums) == 0 {
			b.WriteString("\n " + styleDim.Render("Press / to search albums"))
			return b.String()
		}
		rows := make([]string, len(a.searchAlbums))
		for i, alb := range a.searchAlbums {
			rows[i] = fmt.Sprintf("  %-4s  %s  %s  %s",
				fmt.Sprintf("%d.", i+1),
				padRight(alb.Title, 38),
				padRight(alb.Artist, 26),
				styleDim.Render(alb.ReleaseDate),
			)
		}
		b.WriteString(a.renderSimpleList(rows, a.searchCursor, listHeight))
	case catArtists:
		if len(a.searchArtists) == 0 {
			b.WriteString("\n " + styleDim.Render("Press / to search artists"))
			return b.String()
		}
		rows := make([]string, len(a.searchArtists))
		for i, art := range a.searchArtists {
			rows[i] = fmt.Sprintf("  %-4s  %s", fmt.Sprintf("%d.", i+1), art.Name)
		}
		b.WriteString(a.renderSimpleList(rows, a.searchCursor, listHeight))
	}
	return b.String()
}

func (a *App) renderTrackTable(tracks []model.Track, cursor int, maxRows int) string {
	if maxRows < 1 {
		maxRows = 1
	}
	start := 0
	if cursor >= maxRows {
		start = cursor - maxRows + 1
	}
	end := min(len(tracks), start+maxRows)

	titleW := max(18, (a.width-20)*45/100)
	artistW := max(14, (a.width-20)*28/100)
	albumW := max(10, a.width-titleW-artistW-18)

	var b strings.Builder
	for i := start; i < end; i++ {
		t := tracks[i]
		line := fmt.Sprintf(" %3d  %s  %s  %s  %s",
			i+1,
			padRight(t.Title, titleW),
			padRight(t.Artist, artistW),
			padRight(t.Album, albumW),
			formatSeconds(t.Duration),
		)
		if i == cursor {
			b.WriteString(styleSelected.Render(padRight(line, a.width)))
		} else {
			b.WriteString(styleText.Render(line))
		}
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (a *App) renderSimpleList(rows []string, cursor int, maxRows int) string {
	if maxRows < 1 {
		maxRows = 1
	}
	start := 0
	if cursor >= maxRows {
		start = cursor - maxRows + 1
	}
	end := min(len(rows), start+maxRows)
	var b strings.Builder
	for i := start; i < end; i++ {
		if i == cursor {
			b.WriteString(styleSelected.Render(padRight(rows[i], a.width)))
		} else {
			b.WriteString(styleText.Render(rows[i]))
		}
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
