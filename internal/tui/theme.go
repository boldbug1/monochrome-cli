package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// Monochrome palette inspired by monochrome.st.
var (
	colorBg       = lipgloss.Color("#000000")
	colorSurface  = lipgloss.Color("#0a0a0a")
	colorBorder   = lipgloss.Color("#262626")
	colorDim      = lipgloss.Color("#525252")
	colorMuted    = lipgloss.Color("#a3a3a3")
	colorText     = lipgloss.Color("#f5f5f5")
	colorPure     = lipgloss.Color("#ffffff")
	colorInvertBg = lipgloss.Color("#f5f5f5")
	colorInvertFg = lipgloss.Color("#000000")

	vizRamp = []lipgloss.Color{
		lipgloss.Color("#3a3a3a"),
		lipgloss.Color("#595959"),
		lipgloss.Color("#7a7a7a"),
		lipgloss.Color("#9e9e9e"),
		lipgloss.Color("#c2c2c2"),
		lipgloss.Color("#e0e0e0"),
		lipgloss.Color("#f5f5f5"),
		lipgloss.Color("#ffffff"),
	}

	styleBrand = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPure).
			Padding(0, 1)

	styleTab = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorInvertFg).
			Background(colorInvertBg).
			Padding(0, 1)

	styleMuted = lipgloss.NewStyle().Foreground(colorMuted)
	styleDim   = lipgloss.NewStyle().Foreground(colorDim)
	styleText  = lipgloss.NewStyle().Foreground(colorText)
	styleBold  = lipgloss.NewStyle().Bold(true).Foreground(colorPure)

	styleSelected = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorInvertFg).
			Background(colorInvertBg)

	styleBadge = lipgloss.NewStyle().
			Foreground(colorText).
			Border(lipgloss.NormalBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	stylePill = lipgloss.NewStyle().
			Foreground(colorBg).
			Background(colorMuted).
			Bold(true).
			Padding(0, 1)

	styleModal = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorText).
			Background(colorSurface).
			Foreground(colorText).
			Padding(1, 2)

	styleDivider = lipgloss.NewStyle().Foreground(colorBorder)

	styleNowPlaying = lipgloss.NewStyle().
			Foreground(colorPure).
			Bold(true)
)

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	m := total / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}

func formatSeconds(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func padRight(s string, width int) string {
	r := []rune(s)
	if len(r) >= width {
		return truncate(s, width)
	}
	return s + strings.Repeat(" ", width-len(r))
}

func renderProgressBar(pos, dur time.Duration, width int) string {
	if width < 6 {
		width = 6
	}
	ratio := 0.0
	if dur > 0 {
		ratio = float64(pos) / float64(dur)
		if ratio < 0 {
			ratio = 0
		}
		if ratio > 1 {
			ratio = 1
		}
	}
	knob := int(ratio * float64(width-1))
	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i < knob:
			b.WriteString(styleText.Render("━"))
		case i == knob:
			b.WriteString(styleBold.Render("●"))
		default:
			b.WriteString(styleDim.Render("─"))
		}
	}
	return b.String()
}

func hline(width int) string {
	if width <= 0 {
		return ""
	}
	return styleDivider.Render(strings.Repeat("─", width))
}
