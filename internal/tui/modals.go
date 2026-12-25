package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"monochrome-cli/internal/model"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalHelp
	modalTextInput
	modalAddToPlaylist
)

type textInputPurpose int

const (
	purposeCreatePlaylist textInputPurpose = iota
	purposeRenamePlaylist
	purposeAddInstance
	purposeSetDownloadDir
	purposeSetSessionToken
	purposeCreatePlaylistAndAdd
)

func (a *App) renderModal() string {
	switch a.modal {
	case modalHelp:
		return a.renderHelpModal()
	case modalTextInput:
		return a.renderTextInputModal()
	case modalAddToPlaylist:
		return a.renderAddToPlaylistModal()
	default:
		return ""
	}
}

func (a *App) renderHelpModal() string {
	var b strings.Builder
	b.WriteString(styleBold.Render("MONOCHROME-CLI — KEYBINDINGS"))
	b.WriteString("\n\n")
	for _, sec := range helpSections {
		b.WriteString(styleBold.Render(sec.title))
		b.WriteString("\n")
		for _, it := range sec.items {
			b.WriteString(fmt.Sprintf("  %s  %s\n",
				styleText.Render(padRight(it.key, 16)),
				styleMuted.Render(it.desc),
			))
		}
		b.WriteString("\n")
	}
	b.WriteString(styleDim.Render("Press Esc or ? to close"))
	return styleModal.Width(min(a.width-6, 68)).Render(b.String())
}

func (a *App) renderTextInputModal() string {
	var title, hint string
	switch a.inputPurpose {
	case purposeCreatePlaylist, purposeCreatePlaylistAndAdd:
		title = "New Playlist"
		hint = "Enter a name for the playlist"
	case purposeRenamePlaylist:
		title = "Rename Playlist"
		hint = "Enter the new playlist name"
	case purposeAddInstance:
		title = "Add Custom API Instance (Dev Mode)"
		hint = "Example: https://your-hifi-api.example.com"
	case purposeSetDownloadDir:
		title = "Set Download Directory"
		hint = "Enter absolute or relative folder path"
	case purposeSetSessionToken:
		title = "Playback Session Token (apiv2.monochrome.st)"
		hint = "Paste token, full stream URL (?s=...), or localStorage JSON.\nTip: on monochrome.st console run: copy(localStorage.getItem('playback-session'))"
	}

	var b strings.Builder
	b.WriteString(styleBold.Render(title))
	b.WriteString("\n")
	b.WriteString(styleDim.Render(hint))
	b.WriteString("\n\n")
	b.WriteString(a.modalInput.View())
	b.WriteString("\n\n")
	b.WriteString(styleDim.Render("Enter to confirm  •  Esc to cancel"))
	return styleModal.Width(min(a.width-6, 58)).Render(b.String())
}

func (a *App) renderAddToPlaylistModal() string {
	var b strings.Builder
	b.WriteString(styleBold.Render("Add to Playlist"))
	b.WriteString("\n")
	if a.pendingTrack != nil {
		b.WriteString(styleMuted.Render(truncate(a.pendingTrack.Title+" — "+a.pendingTrack.Artist, 50)))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	playlists := a.store.Playlists()
	rows := len(playlists) + 1 // +1 for "Create new playlist"
	for i := 0; i < rows; i++ {
		var label string
		if i == 0 {
			label = "+ Create new playlist..."
		} else {
			p := playlists[i-1]
			label = fmt.Sprintf("%s  (%d tracks)", p.Name, len(p.Tracks))
		}
		line := "  " + padRight(label, 46)
		if i == a.modalCursor {
			b.WriteString(styleSelected.Render(line))
		} else {
			b.WriteString(styleText.Render(line))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(styleDim.Render("↑/↓ select  •  Enter add  •  Esc cancel"))
	return styleModal.Width(min(a.width-6, 56)).Render(b.String())
}

func (a *App) openTextModal(purpose textInputPurpose, initial string, placeholder string, targetID string) {
	a.modal = modalTextInput
	a.inputPurpose = purpose
	a.modalTargetID = targetID
	a.modalInput.SetValue(initial)
	a.modalInput.Placeholder = placeholder
	a.modalInput.Focus()
}

func (a *App) openAddToPlaylist(track model.Track) {
	cp := track
	a.pendingTrack = &cp
	a.modal = modalAddToPlaylist
	a.modalCursor = 0
}

func overlayCenter(bg, fg string, width, height int) string {
	_ = bg
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, fg,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceForeground(colorBg),
	)
}
