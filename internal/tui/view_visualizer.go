package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"monochrome-cli/internal/model"
)

func (a *App) renderVisualizerView(height int) string {
	snap := a.player.Snapshot()
	canvasH := height - 3
	if canvasH < 5 {
		canvasH = 5
	}
	canvasW := a.width - 4
	if canvasW < 16 {
		canvasW = 16
	}

	var b strings.Builder
	modeTag := fmt.Sprintf("MODE: %s", strings.ToUpper(string(a.vizMode)))
	b.WriteString(" " + styleBold.Render("VISUALIZER") + "  " + stylePill.Render(modeTag) + "  " + styleDim.Render("Press v to cycle (bars / mirror / oscilloscope)") + "\n")

	switch a.vizMode {
	case model.VizBars:
		bars := min(canvasW/2, 72)
		spec, peaks, _ := a.player.Analyzer().Snapshot(bars)
		b.WriteString(renderBars(spec, peaks, bars, canvasH, a.width))
	case model.VizMirror:
		bars := min(canvasW/2, 72)
		spec, _, _ := a.player.Analyzer().Snapshot(bars)
		b.WriteString(renderMirror(spec, bars, canvasH, a.width))
	case model.VizOscilloscope:
		_, _, wave := a.player.Analyzer().Snapshot(32)
		b.WriteString(renderOscilloscope(wave, canvasW, canvasH))
	}

	b.WriteString("\n")
	caption := "Idle"
	if snap.CurrentTrack != nil {
		caption = fmt.Sprintf("%s — %s", snap.CurrentTrack.Title, snap.CurrentTrack.Artist)
		if snap.StreamCodec != "" {
			caption += "  ·  " + strings.ToUpper(snap.StreamCodec)
		}
	}
	b.WriteString(" " + styleMuted.Render(truncate(caption, a.width-2)))
	return b.String()
}

func renderBars(spec, peaks []float64, bars, height, totalWidth int) string {
	blocks := []rune(" ▁▂▃▄▅▆▇█")
	barWidth := bars * 2
	leftPad := max(0, (totalWidth-barWidth)/2)
	pad := strings.Repeat(" ", leftPad)

	var out strings.Builder
	for row := height - 1; row >= 0; row-- {
		out.WriteString(pad)
		colorIdx := min(len(vizRamp)-1, row*len(vizRamp)/max(height, 1))
		st := lipgloss.NewStyle().Foreground(vizRamp[colorIdx])
		for i := 0; i < bars; i++ {
			v := spec[i] * float64(height)
			cell := " "
			if v >= float64(row+1) {
				cell = "█"
			} else if v > float64(row) {
				frac := v - float64(row)
				idx := int(frac * float64(len(blocks)-1))
				if idx < 1 {
					idx = 1
				}
				cell = string(blocks[idx])
			} else {
				pRow := int(peaks[i] * float64(height-1))
				if peaks[i] > 0.02 && pRow == row {
					out.WriteString(styleBold.Render("▔") + " ")
					continue
				}
			}
			out.WriteString(st.Render(cell) + " ")
		}
		if row > 0 {
			out.WriteString("\n")
		}
	}
	return out.String()
}

func renderMirror(spec []float64, bars, height, totalWidth int) string {
	mid := height / 2
	if mid < 1 {
		mid = 1
	}
	barWidth := bars * 2
	leftPad := max(0, (totalWidth-barWidth)/2)
	pad := strings.Repeat(" ", leftPad)

	var out strings.Builder
	for row := 0; row < height; row++ {
		dist := math.Abs(float64(row) - float64(mid))
		normDist := dist / float64(max(mid, 1))
		colorIdx := min(len(vizRamp)-1, int((1.0-normDist)*float64(len(vizRamp)-1)))
		st := lipgloss.NewStyle().Foreground(vizRamp[colorIdx])

		out.WriteString(pad)
		for i := 0; i < bars; i++ {
			amp := spec[i] * float64(mid)
			if row == mid {
				out.WriteString(styleText.Render("━") + " ")
			} else if dist <= amp {
				out.WriteString(st.Render("█") + " ")
			} else {
				out.WriteString("  ")
			}
		}
		if row < height-1 {
			out.WriteString("\n")
		}
	}
	return out.String()
}

func renderOscilloscope(wave []float64, width, height int) string {
	grid := make([][]rune, height)
	for r := range grid {
		grid[r] = make([]rune, width)
		for c := range grid[r] {
			grid[r][c] = ' '
		}
	}
	mid := height / 2
	for c := 0; c < width; c++ {
		grid[mid][c] = '·'
	}
	if len(wave) > 0 {
		for x := 0; x < width; x++ {
			idx := x * len(wave) / width
			s := wave[idx]
			if s > 1 {
				s = 1
			}
			if s < -1 {
				s = -1
			}
			y := mid - int(s*float64(mid-1)*1.4)
			if y < 0 {
				y = 0
			}
			if y >= height {
				y = height - 1
			}
			grid[y][x] = '█'
		}
	}

	var out strings.Builder
	for r := 0; r < height; r++ {
		out.WriteString("  ")
		for c := 0; c < width; c++ {
			ch := grid[r][c]
			if ch == '█' {
				out.WriteString(styleBold.Render("█"))
			} else if ch == '·' {
				out.WriteString(styleDim.Render("·"))
			} else {
				out.WriteByte(' ')
			}
		}
		if r < height-1 {
			out.WriteString("\n")
		}
	}
	return out.String()
}
