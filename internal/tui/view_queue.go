package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (a *App) handleQueueKey(key string) (tea.Model, tea.Cmd) {
	tracks, _, _, _ := a.player.Queue().Snapshot()
	n := len(tracks)
	if a.queueCursor >= n && n > 0 {
		a.queueCursor = n - 1
	}

	switch key {
	case "up", "k":
		if a.queueCursor > 0 {
			a.queueCursor--
		}
	case "down", "j":
		if a.queueCursor < n-1 {
			a.queueCursor++
		}
	case "enter":
		if n > 0 {
			a.player.JumpTo(a.queueCursor)
		}
	case "u":
		if a.queueCursor > 0 {
			a.player.Queue().MoveUp(a.queueCursor)
			a.queueCursor--
		}
	case "d":
		if a.queueCursor < n-1 {
			a.player.Queue().MoveDown(a.queueCursor)
			a.queueCursor++
		}
	case "x":
		if n > 0 {
			a.player.Queue().Remove(a.queueCursor)
			if a.queueCursor > 0 && a.queueCursor >= n-1 {
				a.queueCursor--
			}
		}
	case "C":
		a.player.Queue().Clear()
		a.queueCursor = 0
		a.status = "Queue cleared"
	case "a":
		if n > 0 && a.queueCursor < n {
			a.openAddToPlaylist(tracks[a.queueCursor])
		}
	}
	return a, nil
}

func (a *App) renderQueueView(height int) string {
	tracks, current, shuffle, repeat := a.player.Queue().Snapshot()
	var b strings.Builder

	meta := fmt.Sprintf(" %s  %s  •  %d tracks  •  Shuffle: %v  •  Repeat: %s",
		styleBold.Render("PLAYBACK QUEUE"),
		styleDim.Render("Enter play • u/d reorder • x remove • C clear • s shuffle • r repeat"),
		len(tracks),
		shuffle,
		strings.ToUpper(string(repeat)),
	)
	b.WriteString(meta + "\n" + hline(a.width) + "\n")

	if len(tracks) == 0 {
		b.WriteString("\n " + styleDim.Render("Queue is empty — search tracks (1) or pick a playlist (2)."))
		return b.String()
	}

	rows := height - 2
	if rows < 1 {
		rows = 1
	}
	start := 0
	if a.queueCursor >= rows {
		start = a.queueCursor - rows + 1
	}
	end := min(len(tracks), start+rows)

	titleW := max(18, (a.width-24)*48/100)
	artistW := max(14, (a.width-24)*30/100)

	for i := start; i < end; i++ {
		t := tracks[i]
		prefix := fmt.Sprintf("%2d", i+1)
		if i == current {
			prefix = "▶ "
		}
		line := fmt.Sprintf(" %s  %s  %s  %s",
			prefix,
			padRight(t.Title, titleW),
			padRight(t.Artist, artistW),
			formatSeconds(t.Duration),
		)
		if i == a.queueCursor {
			b.WriteString(styleSelected.Render(padRight(line, a.width)))
		} else if i == current {
			b.WriteString(styleNowPlaying.Render(line))
		} else {
			b.WriteString(styleText.Render(line))
		}
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
