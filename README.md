<div align="center">

<br />

<img src="docs/logo.svg" width="108" height="108" alt="monochrome-cli logo" />

<h1>monochrome-cli</h1>

<p>Music in your terminal. Lossless, no ads, no browser.</p>

<p>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/go-1.26+-0b0c0e?style=flat-square&labelColor=18181b" alt="Go" /></a>
  <img src="https://img.shields.io/badge/platform-win%20%7C%20mac%20%7C%20linux-0b0c0e?style=flat-square&labelColor=18181b" alt="Platform" />
  <a href="https://github.com/boldbug1/monochrome-cli/stargazers"><img src="https://img.shields.io/github/stars/boldbug1/monochrome-cli?style=flat-square&labelColor=18181b&color=0b0c0e" alt="Stars" /></a>
  <img src="https://img.shields.io/badge/license-MIT-0b0c0e?style=flat-square&labelColor=18181b" alt="MIT License" />
  <a href="https://monochrome.st"><img src="https://img.shields.io/badge/powered%20by-monochrome.st-0b0c0e?style=flat-square&labelColor=18181b" alt="monochrome.st" /></a>
</p>

<p>
  <code>tui</code>
  <code>flac</code>
  <code>lossless</code>
  <code>mpv</code>
  <code>ffmpeg</code>
  <code>visualizer</code>
  <code>lyrics</code>
</p>

<br />

<img src="docs/search.png" width="820" alt="Search view" />

<br /><br />

<table>
  <tr>
    <td align="center"><img src="docs/visualizer.png" width="265" alt="Visualizer" /></td>
    <td align="center"><img src="docs/lyrics.png" width="265" alt="Synced lyrics" /></td>
    <td align="center"><img src="docs/playlists.png" width="265" alt="Playlists" /></td>
  </tr>
  <tr>
    <td align="center"><sub>Visualizer</sub></td>
    <td align="center"><sub>Synced lyrics</sub></td>
    <td align="center"><sub>Playlists</sub></td>
  </tr>
</table>

<p>
  <a href="#setup">Setup</a> ·
  <a href="#playback-setup">Playback Setup</a> ·
  <a href="#keys">Keys</a> ·
  <a href="#license">License</a> ·
  <a href="https://monochrome.st">monochrome.st</a>
</p>

</div>

---

## Setup

The setup script checks what's already installed, installs only what's missing (`mpv`, `ffmpeg`, `go`), and saves progress as it goes — so if it stops or you run it twice, it picks up right where it left off.

**Windows (PowerShell)**
```powershell
git clone https://github.com/boldbug1/monochrome-cli.git
cd monochrome-cli
.\setup.ps1
```

**macOS / Linux**
```bash
git clone https://github.com/boldbug1/monochrome-cli.git
cd monochrome-cli
chmod +x setup.sh && ./setup.sh
```

> To force a fresh rebuild, pass `-Reset` (Windows) or `--reset` (macOS/Linux).

<details>
<summary>Manual setup</summary>

```powershell
# Windows
winget install mpv.net Gyan.FFmpeg GoLang.Go

# macOS
brew install mpv ffmpeg go

# Linux (Ubuntu/Debian)
sudo apt install mpv ffmpeg golang-go

# Build and run
go build -o monochrome ./cmd/monochrome
./monochrome   # Windows: .\monochrome.exe
```

</details>

## Playback Setup

Searching works right away. To play audio, connect once with the small browser helper in `extension/`:

1. Open `edge://extensions` or `chrome://extensions`
2. Enable **Developer mode**, click **Load unpacked**, and select `extension/`
3. Press `6` then `o` inside the app to open `monochrome.st`, and play any track once

It syncs automatically in the background from there — no DevTools, no copying tokens.

## Keys

| Key | Action |
| --- | --- |
| `/` | Search tracks, albums, artists |
| `1`–`6` / `Tab` | Switch views |
| `j` `k` / `↑` `↓` | Move cursor |
| `Enter` | Play / open |
| `Space` | Pause / resume |
| `n` / `p` | Next / previous |
| `h` `l` / `←` `→` | Seek 5s |
| `-` / `+` / `m` | Volume / mute |
| `s` / `r` | Shuffle / repeat |
| `v` | Visualizer mode (`bars` / `mirror` / `oscilloscope`) |
| `,` / `.` / `0` | Nudge lyrics timing / reset |
| `a` / `e` / `d` | Add to playlist / queue / download |
| `?` / `Q` | Help / quit |

---

## License

MIT

---

> Built on top of [monochrome.st](https://monochrome.st) — consider donating to them if you use this.
