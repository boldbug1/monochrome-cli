package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"monochrome-cli/internal/lyrics"
)

func (a *App) handleLyricsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case ",", "<":
		a.lyricOffset -= 500 * time.Millisecond
		a.status = fmt.Sprintf("Lyrics offset: %+.1fs", a.lyricOffset.Seconds())
	case ".", ">":
		a.lyricOffset += 500 * time.Millisecond
		a.status = fmt.Sprintf("Lyrics offset: %+.1fs", a.lyricOffset.Seconds())
	case "0":
		a.lyricOffset = 0
		a.status = "Lyrics offset reset"
	}
	return a, nil
}

func (a *App) renderLyricsView(height int) string {
	snap := a.player.Snapshot()
	if snap.CurrentTrack != nil && snap.CurrentTrack.ID != a.lyricTrackID {
		a.lyricTrackID = snap.CurrentTrack.ID
		a.lyricOffset = 0
	}

	var b strings.Builder

	header := " " + styleBold.Render("LYRICS")
	if snap.CurrentTrack != nil {
		header += "  " + styleMuted.Render(snap.CurrentTrack.Title+" — "+snap.CurrentTrack.Artist)
	}
	if snap.Lyrics != nil && snap.Lyrics.Synced {
		header += "  " + stylePill.Render("SYNCED")
		if a.lyricOffset != 0 {
			header += "  " + styleMuted.Render(fmt.Sprintf("%+.1fs", a.lyricOffset.Seconds()))
		}
		header += "  " + styleDim.Render(",/. sync · 0 reset")
	}
	b.WriteString(header + "\n" + hline(a.width) + "\n")

	rows := height - 2
	if rows < 3 {
		rows = 3
	}

	if snap.CurrentTrack == nil {
		b.WriteString("\n" + lipgloss.Place(a.width, rows-1, lipgloss.Center, lipgloss.Center,
			styleDim.Render("Play a track to fetch lyrics from lrclib.net")))
		return b.String()
	}
	if snap.Lyrics == nil {
		b.WriteString("\n" + lipgloss.Place(a.width, rows-1, lipgloss.Center, lipgloss.Center,
			styleMuted.Render("Fetching lyrics...")))
		return b.String()
	}
	if len(snap.Lyrics.Lines) == 0 {
		msg := "No lyrics found"
		if snap.Lyrics.Error != "" {
			msg = snap.Lyrics.Error
		}
		b.WriteString("\n" + lipgloss.Place(a.width, rows-1, lipgloss.Center, lipgloss.Center,
			styleDim.Render(msg)))
		return b.String()
	}

	lines := snap.Lyrics.Lines
	active := -1
	start := 0
	if snap.Lyrics.Synced {
		adjustedPos := snap.Position + a.lyricOffset
		if adjustedPos < 0 {
			adjustedPos = 0
		}
		active = lyrics.ActiveLineIndex(lines, adjustedPos)
		if active >= 0 {
			start = active - rows/2
		}
	}
	if start < 0 {
		start = 0
	}
	end := min(len(lines), start+rows)

	for i := start; i < end; i++ {
		text := strings.TrimSpace(lines[i].Text)
		if text == "" {
			text = "·"
		}
		text = truncate(text, max(16, a.width-8))
		var styled string
		switch {
		case snap.Lyrics.Synced && i == active:
			styled = styleBold.Render(text)
		case snap.Lyrics.Synced && (i == active-1 || i == active+1):
			styled = styleText.Render(text)
		default:
			styled = styleDim.Render(text)
		}
		b.WriteString(lipgloss.PlaceHorizontal(a.width, lipgloss.Center, styled))
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
