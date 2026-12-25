# monochrome-cli

Music in your terminal. **No ads. No limits. Lossless quality.**

Search any song, save local playlists, follow synced lyrics, download tracks for offline listening, and watch a live audio visualizer — all from one clean window.

![Search songs in monochrome-cli](docs/search.png)

> Built on top of **[monochrome.st](https://monochrome.st)**. If you enjoy this app, please consider donating to support the original project.

---

## Screenshots

| Live Visualizer | Synced Lyrics |
| :---: | :---: |
| ![Audio visualizer](docs/visualizer.png) | ![Synced lyrics](docs/lyrics.png) |

| Local Playlists |
| :---: |
| ![Local playlists](docs/playlists.png) |

---

## Quick Setup (3 Minutes)

### 1. Install what it needs

You only need two free tools installed on your computer:
- **`mpv`** (plays the audio)
- **`ffmpeg`** (powers the visualizer & downloads)
- **`Go`** (to build from source)

**Windows (PowerShell):**
```powershell
winget install mpv.net
winget install Gyan.FFmpeg
winget install GoLang.Go
```

**macOS:**
```bash
brew install mpv ffmpeg go
```

**Linux (Ubuntu/Debian):**
```bash
sudo apt install mpv ffmpeg golang-go
```

### 2. Download and run

```bash
git clone https://github.com/boldbug1/monochrome-cli.git
cd monochrome-cli
go build -o monochrome ./cmd/monochrome
```

- **Windows:** `.\monochrome.exe`
- **macOS / Linux:** `./monochrome`

### 3. Connect playback once (no DevTools)

Searching works right away. To play audio from `monochrome.st`, load the included helper extension **once**:

1. Open **`edge://extensions`** (or **`chrome://extensions`**).
2. Turn on **Developer mode** and click **Load unpacked**.
3. Pick the **`extension`** folder inside `monochrome-cli`.
4. Open **`https://monochrome.st`** (or press **`6` → `o`** inside the app) and play any song once.

That's it — your playback session syncs automatically in the background, and songs start playing right away.

---

## Controls

| Key | Action |
| --- | --- |
| `/` | Search songs, albums, or artists |
| `1` – `6` or `Tab` | Switch views (`Search`, `Playlists`, `Queue`, `Viz`, `Lyrics`, `Settings`) |
| `↑` / `↓` or `j` / `k` | Move up / down |
| `Enter` | Play or open |
| `Space` | Play / Pause |
| `n` / `p` | Next / Previous track |
| `←` / `→` or `h` / `l` | Seek `-5s` / `+5s` |
| `-` / `+` | Volume down / up |
| `m` | Mute / Unmute |
| `s` / `r` | Shuffle / Repeat |
| `v` | Switch visualizer (`bars` / `mirror` / `oscilloscope`) |
| `,` / `.` | Nudge lyrics timing (`-0.5s` / `+0.5s`, `0` to reset) |
| `a` | Add song to a playlist |
| `e` / `E` | Add to queue / Play next |
| `d` | Download song (FLAC / M4A) |
| `?` | Show all shortcuts |
| `Q` | Quit |

---

## Support Monochrome

`monochrome-cli` is free and open-source, powered by **[monochrome.st](https://monochrome.st)**. Please consider donating to them to help keep the service alive.

## License

MIT — contributions and issues are welcome.
