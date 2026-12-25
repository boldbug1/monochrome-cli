package tui

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"monochrome-cli/internal/model"
)

func openBrowserURL(target string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	case "darwin":
		cmd = exec.Command("open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	_ = cmd.Start()
}

func formatSessionStatus(token string, expires int64) string {
	if token == "" {
		return "not set (load ./extension once & press o — zero DevTools)"
	}
	if expires <= 0 {
		return "configured (expiry unknown)"
	}
	rem := time.Until(time.Unix(expires, 0))
	if rem <= 0 {
		return "expired (open monochrome.st with extension to auto-renew)"
	}
	hrs := int(rem.Hours())
	mins := int(rem.Minutes()) % 60
	if hrs > 0 {
		return fmt.Sprintf("valid (%dh %dm left)", hrs, mins)
	}
	return fmt.Sprintf("valid (%dm left)", max(1, mins))
}

func (a *App) probeInstancesCmd() tea.Cmd {
	cfg := a.store.Config()
	instances := append([]model.Instance(nil), cfg.Instances...)
	a.probing = true
	a.status = "Probing instances..."
	return func() tea.Msg {
		var wg sync.WaitGroup
		for i := range instances {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				ms, ok := a.api.ProbeInstance(context.Background(), instances[idx].URL)
				instances[idx].LatencyMs = ms
				instances[idx].Healthy = ok
				instances[idx].Probed = true
			}(i)
		}
		wg.Wait()
		return probeResultMsg{instances: instances}
	}
}

func (a *App) handleSettingsKey(key string) (tea.Model, tea.Cmd) {
	cfg := a.store.Config()
	qualities := model.AllQualities()

	switch key {
	case "c":
		a.openTextModal(purposeAddInstance, "", "https://your-hifi-api.example.com", "")
		return a, nil
	case "D":
		a.openTextModal(purposeSetDownloadDir, cfg.DownloadDir, cfg.DownloadDir, "")
		return a, nil
	case "o", "O":
		openBrowserURL("https://monochrome.st")
		a.status = "Opened https://monochrome.st in browser"
		return a, nil
	case "t", "T":
		a.openTextModal(purposeSetSessionToken, "", "Paste token, ?s= URL, or JSON", "")
		return a, nil
	case "q":
		// Cycle quality quickly.
		a.qualCursor = (a.qualCursor + 1) % len(qualities)
		cfg.Quality = qualities[a.qualCursor]
		_ = a.store.SaveConfig(cfg)
		a.player.SetQuality(cfg.Quality)
		a.status = "Quality set to " + cfg.Quality.Label()
		return a, nil
	case "up", "k":
		if a.instCursor > 0 {
			a.instCursor--
		}
	case "down", "j":
		if a.instCursor < len(cfg.Instances)-1 {
			a.instCursor++
		}
	case "enter":
		if a.instCursor >= 0 && a.instCursor < len(cfg.Instances) {
			u := cfg.Instances[a.instCursor].URL
			cfg.ActiveInstance = u
			_ = a.store.SaveConfig(cfg)
			a.api.SetActiveURL(u)
			a.status = "Active instance: " + u
		}
	case "x":
		if a.instCursor >= 0 && a.instCursor < len(cfg.Instances) && cfg.Instances[a.instCursor].Custom {
			removed := cfg.Instances[a.instCursor].URL
			cfg.Instances = append(cfg.Instances[:a.instCursor], cfg.Instances[a.instCursor+1:]...)
			if cfg.ActiveInstance == removed && len(cfg.Instances) > 0 {
				cfg.ActiveInstance = cfg.Instances[0].URL
			}
			_ = a.store.SaveConfig(cfg)
			a.api.SetInstances(cfg.Instances)
			a.api.SetActiveURL(cfg.ActiveInstance)
			if a.instCursor > 0 {
				a.instCursor--
			}
			a.status = "Removed custom instance"
		}
	}
	return a, nil
}

func (a *App) renderSettingsView(height int) string {
	cfg := a.store.Config()
	var b strings.Builder

	b.WriteString(" " + styleBold.Render("SETTINGS & DOWNLOADS") + "  " +
		styleDim.Render("p ping • c custom URL • O open web • T paste session • q quality • D dir") + "\n")
	b.WriteString(hline(a.width) + "\n")

	// Streaming quality pills.
	var qPills []string
	for _, q := range model.AllQualities() {
		if q == cfg.Quality {
			qPills = append(qPills, stylePill.Render(q.Label()))
		} else {
			qPills = append(qPills, styleMuted.Render(" "+q.Label()+" "))
		}
	}
	b.WriteString(" Quality:   " + strings.Join(qPills, "  ") + "\n")
	b.WriteString(" Session:   " + styleMuted.Render(formatSessionStatus(cfg.SessionToken, cfg.SessionExpires)) + "\n")
	if a.bridgeState != nil {
		running, addr, bErr := a.bridgeState()
		if running {
			b.WriteString(" Bridge:    " + styleMuted.Render(fmt.Sprintf("listening on %s (extension auto-sync ready)", addr)) + "\n")
		} else {
			b.WriteString(" Bridge:    " + styleDim.Render(fmt.Sprintf("offline (%s)", bErr)) + "\n")
		}
	}
	b.WriteString(" Downloads: " + styleMuted.Render(cfg.DownloadDir) + "\n")
	b.WriteString(" Config:    " + styleDim.Render(a.store.Dir()) + "\n\n")

	// Instances section.
	instTitle := " API INSTANCES"
	if a.probing {
		instTitle += " (probing...)"
	}
	b.WriteString(styleBold.Render(instTitle) + "\n")
	for i, inst := range cfg.Instances {
		activeMark := "  "
		if inst.URL == cfg.ActiveInstance {
			activeMark = "● "
		}
		status := styleDim.Render("unprobed")
		if inst.Probed {
			if inst.Healthy {
				status = styleText.Render(fmt.Sprintf("%4dms OK", inst.LatencyMs))
			} else {
				status = styleDim.Render("OFFLINE ")
			}
		}
		customTag := ""
		if inst.Custom {
			customTag = " [DEV]"
		}
		line := fmt.Sprintf(" %s%s  %s  %s%s",
			activeMark,
			padRight(inst.Name, 18),
			padRight(inst.URL, max(24, a.width-44)),
			status,
			customTag,
		)
		if i == a.instCursor {
			b.WriteString(styleSelected.Render(padRight(line, a.width)))
		} else {
			b.WriteString(styleText.Render(line))
		}
		b.WriteString("\n")
	}

	b.WriteString("\n" + styleBold.Render(" DOWNLOAD QUEUE") + "\n")
	jobs := a.dl.Jobs()
	if len(jobs) == 0 {
		b.WriteString(styleDim.Render("   No downloads yet — press d on any track in Search to download.\n"))
		return b.String()
	}

	maxJobs := max(1, height-14)
	if maxJobs > len(jobs) {
		maxJobs = len(jobs)
	}
	for i := 0; i < maxJobs; i++ {
		j := jobs[i]
		var state string
		switch j.Status {
		case model.DownloadPending:
			state = "PENDING"
		case model.DownloadRunning:
			state = fmt.Sprintf("%3.0f%%", j.Progress*100)
		case model.DownloadDone:
			state = "DONE"
		case model.DownloadFailed:
			state = "FAIL"
		}
		b.WriteString(fmt.Sprintf("   [%s]  %s — %s\n",
			padRight(state, 7),
			truncate(j.Track.Title, 32),
			truncate(j.Track.Artist, 22),
		))
	}
	return b.String()
}
