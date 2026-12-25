<div align="center">

<br />

<img src="docs/logo.svg" width="108" height="108" alt="monochrome-cli logo" />

<h1>monochrome-cli</h1>

<p>music in your terminal. lossless, no ads, no browser.</p>

<p>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/go-1.26+-f4f4f2?style=flat-square&labelColor=18181b&color=0b0c0e" alt="Go" /></a>
  <img src="https://img.shields.io/badge/platform-win%20%7C%20mac%20%7C%20linux-f4f4f2?style=flat-square&labelColor=18181b&color=0b0c0e" alt="Platform" />
  <a href="https://github.com/boldbug1/monochrome-cli/stargazers"><img src="https://img.shields.io/github/stars/boldbug1/monochrome-cli?style=flat-square&labelColor=18181b&color=0b0c0e" alt="Stars" /></a>
  <img src="https://img.shields.io/badge/license-MIT-f4f4f2?style=flat-square&labelColor=18181b&color=0b0c0e" alt="MIT License" />
  <a href="https://monochrome.st"><img src="https://img.shields.io/badge/powered%20by-monochrome.st-f4f4f2?style=flat-square&labelColor=18181b&color=0b0c0e" alt="monochrome.st" /></a>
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

<img src="docs/search.png" width="820" alt="search view" />

<br /><br />

<table>
  <tr>
    <td align="center"><img src="docs/visualizer.png" width="265" alt="visualizer" /></td>
    <td align="center"><img src="docs/lyrics.png" width="265" alt="synced lyrics" /></td>
    <td align="center"><img src="docs/playlists.png" width="265" alt="playlists" /></td>
  </tr>
  <tr>
    <td align="center"><sub>visualizer</sub></td>
    <td align="center"><sub>synced lyrics</sub></td>
    <td align="center"><sub>playlists</sub></td>
  </tr>
</table>

<p>
  <a href="#install">install</a> ·
  <a href="#playback-setup">playback setup</a> ·
  <a href="#keys">keys</a> ·
  <a href="https://monochrome.st">monochrome.st</a>
</p>

</div>

---

## install

needs [`mpv`](https://mpv.io), [`ffmpeg`](https://ffmpeg.org), and [`go`](https://go.dev).

**windows**
```powershell
winget install mpv.net Gyan.FFmpeg GoLang.Go
```

**macos**
```bash
brew install mpv ffmpeg go
```

**linux**
```bash
sudo apt install mpv ffmpeg golang-go
```

then build and run:
```bash
git clone https://github.com/boldbug1/monochrome-cli.git
cd monochrome-cli
go build -o monochrome ./cmd/monochrome
./monochrome   # windows: .\monochrome.exe
```

## playback setup

searching works right away. to play songs, connect once with the small browser helper in `extension/`:

1. open `edge://extensions` or `chrome://extensions`
2. turn on **developer mode**, hit **load unpacked**, pick `extension/`
3. press `6` then `o` in the app to open `monochrome.st`, and play any track once

it syncs in the background from there. no devtools, no pasting tokens.

## keys

| key | what it does |
| --- | --- |
| `/` | search tracks, albums, artists |
| `1`–`6` / `tab` | switch views |
| `j` `k` / `↑` `↓` | move |
| `enter` | play / open |
| `space` | pause / resume |
| `n` / `p` | next / previous |
| `h` `l` / `←` `→` | seek 5s |
| `-` / `+` / `m` | volume / mute |
| `s` / `r` | shuffle / repeat |
| `v` | visualizer mode (`bars` / `mirror` / `oscilloscope`) |
| `,` / `.` / `0` | nudge lyrics timing / reset |
| `a` / `e` / `d` | add to playlist / queue / download |
| `?` / `Q` | help / quit |

---

<div align="center">

built on top of <a href="https://monochrome.st">monochrome.st</a> — consider donating to them if you use this.

<sub>MIT license</sub>

</div>
