package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (a *App) handlePlaylistKey(key string) (tea.Model, tea.Cmd) {
	playlists := a.store.Playlists()
	if a.plCursor >= len(playlists) && len(playlists) > 0 {
		a.plCursor = len(playlists) - 1
	}

	switch key {
	case "c":
		a.openTextModal(purposeCreatePlaylist, "", "Playlist name", "")
		return a, nil
	case "R":
		if len(playlists) > 0 {
			pl := playlists[a.plCursor]
			a.openTextModal(purposeRenamePlaylist, pl.Name, "New name", pl.ID)
		}
		return a, nil
	}

	if !a.plFocusRight {
		switch key {
		case "up", "k":
			if a.plCursor > 0 {
				a.plCursor--
				a.plTrackCur = 0
			}
		case "down", "j":
			if a.plCursor < len(playlists)-1 {
				a.plCursor++
				a.plTrackCur = 0
			}
		case "enter":
			if len(playlists) > 0 {
				if len(playlists[a.plCursor].Tracks) > 0 {
					a.player.PlayQueue(playlists[a.plCursor].Tracks, 0)
				}
				a.plFocusRight = true
			}
		case "x":
			if len(playlists) > 0 {
				pl := playlists[a.plCursor]
				if err := a.store.DeletePlaylist(pl.ID); err == nil {
					a.status = "Deleted playlist: " + pl.Name
					if a.plCursor > 0 {
						a.plCursor--
					}
				}
			}
		}
		return a, nil
	}

	// Right pane focused (tracks inside selected playlist).
	if len(playlists) == 0 {
		a.plFocusRight = false
		return a, nil
	}
	pl := playlists[a.plCursor]
	nt := len(pl.Tracks)
	switch key {
	case "up", "k":
		if a.plTrackCur > 0 {
			a.plTrackCur--
		}
	case "down", "j":
		if a.plTrackCur < nt-1 {
			a.plTrackCur++
		}
	case "enter":
		if nt > 0 {
			a.player.PlayQueue(pl.Tracks, a.plTrackCur)
		}
	case "u":
		if a.plTrackCur > 0 && a.plTrackCur < nt {
			_ = a.store.MoveTrackUp(pl.ID, a.plTrackCur)
			a.plTrackCur--
		}
	case "d":
		if a.plTrackCur < nt-1 {
			_ = a.store.MoveTrackDown(pl.ID, a.plTrackCur)
			a.plTrackCur++
		}
	case "x":
		if a.plTrackCur >= 0 && a.plTrackCur < nt {
			_ = a.store.RemoveTrack(pl.ID, a.plTrackCur)
			if a.plTrackCur > 0 && a.plTrackCur >= nt-1 {
				a.plTrackCur--
			}
		}
	case "e":
		if a.plTrackCur >= 0 && a.plTrackCur < nt {
			a.player.Queue().Enqueue(pl.Tracks[a.plTrackCur])
			a.status = "Enqueued: " + pl.Tracks[a.plTrackCur].Title
		}
	case "a":
		if a.plTrackCur >= 0 && a.plTrackCur < nt {
			a.openAddToPlaylist(pl.Tracks[a.plTrackCur])
		}
	}
	return a, nil
}

func (a *App) renderPlaylistsView(height int) string {
	playlists := a.store.Playlists()
	leftW := max(24, a.width/3)
	rightW := a.width - leftW - 3
	if rightW < 20 {
		rightW = 20
	}

	var b strings.Builder
	b.WriteString(" " + styleBold.Render("LOCAL PLAYLISTS") + "  " + styleDim.Render("c create  •  R rename  •  x delete  •  h/l pane  •  u/d reorder  •  Enter play") + "\n")
	b.WriteString(hline(a.width) + "\n")

	rows := height - 2
	if rows < 1 {
		rows = 1
	}

	var leftLines []string
	if len(playlists) == 0 {
		leftLines = append(leftLines, styleDim.Render("  No playlists yet"))
		leftLines = append(leftLines, styleDim.Render("  Press c to create"))
	} else {
		for i, p := range playlists {
			label := fmt.Sprintf(" %s (%d)", truncate(p.Name, leftW-8), len(p.Tracks))
			padded := padRight(label, leftW)
			if i == a.plCursor && !a.plFocusRight {
				leftLines = append(leftLines, styleSelected.Render(padded))
			} else if i == a.plCursor {
				leftLines = append(leftLines, styleBold.Render(padded))
			} else {
				leftLines = append(leftLines, styleText.Render(padded))
			}
		}
	}

	var rightLines []string
	if len(playlists) > 0 && a.plCursor < len(playlists) {
		pl := playlists[a.plCursor]
		if len(pl.Tracks) == 0 {
			rightLines = append(rightLines, styleDim.Render("  Empty playlist — press a on any track to add"))
		} else {
			start := 0
			if a.plTrackCur >= rows {
				start = a.plTrackCur - rows + 1
			}
			end := min(len(pl.Tracks), start+rows)
			for i := start; i < end; i++ {
				t := pl.Tracks[i]
				titleW := max(12, rightW-30)
				line := fmt.Sprintf(" %2d  %s  %s  %s",
					i+1,
					padRight(t.Title, titleW),
					padRight(t.Artist, 16),
					formatSeconds(t.Duration),
				)
				padded := padRight(line, rightW)
				if i == a.plTrackCur && a.plFocusRight {
					rightLines = append(rightLines, styleSelected.Render(padded))
				} else {
					rightLines = append(rightLines, styleText.Render(padded))
				}
			}
		}
	}

	for r := 0; r < rows; r++ {
		l := strings.Repeat(" ", leftW)
		if r < len(leftLines) {
			l = leftLines[r]
		}
		rt := ""
		if r < len(rightLines) {
			rt = rightLines[r]
		}
		b.WriteString(l + styleDivider.Render(" │ ") + rt)
		if r < rows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
