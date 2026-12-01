<div align="center">

```
 ░█▀▄░█░░░█▀█░█▀█░█░█░█▀▀░█░░░█▀█░█░█░█▀▄
 ░█▀▄░█░░░█▀█░█░█░█▀▄░█░░░█░░░█░█░█░█░█░█
 ░▀▀░░▀▀▀░▀░▀░▀░▀░▀░▀░▀▀▀░▀▀▀░▀▀▀░▀▀▀░▀▀░
```

**A terminal music player in Y2K Digital style.**
No ads, no browser, ~15 MB of RAM.

**English** · [Русский](README.ru.md) · [Українська](README.uk.md)

</div>

---

```
 ◢◤ BlankCloud ◢◤  ::  digital audio terminal  ::  chrome ································· ░▒▓ ● 05:42
╭─ ◆ NOW PLAYING ◆ ─────────────────────╮╭─ ◆ PLAYLISTS ◆ ─────╮╭─ ◆ NOIZE MC [YT] ◆ ──────────────────╮
│            .::-=++**##**+=-::.         ││⌕ noize mc        20 ││♫ 01 Вселенная бесконечна? · Noi… 04:27│
│         .:=*#%%@@@@@@@@@%%#*=:.        ││▸ ♥ Liked         12 ││  02 Выдыхай · Noize MC           03:25│
│        :+#%@@@@%%####%%@@@@%#+:        ││▸ Imported        208││  03 Ругань из-за стены · Noize … 04:10│
│        ...  (the cover spins 360°)     ││                     ││  04 Вояджер-1 · Noize MC         03:39│
│ Вселенная бесконечна?                  ││                     ││  05 Моё море · Noize MC          02:36│
│ Noize MC YT                            ││                     ││                                       │
│ 00:10 ━◆───────────────────────  04:26 ││                     ││                                       │
│ ▶ PLAY    ▄ ▃ ▄ ▃ ▄ ▅ ▄ ▃ ▅ ▅ ▅ ▅      ││                     ││                                       │
│  ◀◀   ❚❚   ▶▶   ♥                      ││                     ││                                       │
│  ≈ WAVE   ⤮ SHUF   ↻ OFF               ││                     ││                                       │
│ VOL ▮▮▮▮▮▮▮▯▯▯  70                     ││                     ││                                       │
╰────────────────────────────────────────╯╰─────────────────────╯╰───────────────────────────────────────╯
 SPC play   W wave   / search   I import   C new   F ♥   A add   T theme   L lang   ? help   Q quit
```

## Install

### Windows — one command (PowerShell)

```powershell
irm https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.ps1 | iex
```

Installs **mpv** and **yt-dlp** via winget, downloads the latest release and creates the `blankcloud` and `bcd` commands.

### Linux / macOS — one command

```bash
curl -fsSL https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.sh | sh
```

Installs **mpv** (apt / dnf / pacman / zypper / apk / brew) and a fresh **yt-dlp**, then creates `blankcloud` and `bcd` in `~/.local/bin`.

### Manually from Releases

1. Download the file for your system from [Releases](https://github.com/MrSnowman169/BlankCloud/releases/latest):

   | System | File |
   |---|---|
   | Windows (regular PC) | `blankcloud-windows-amd64.exe` |
   | Windows on ARM | `blankcloud-windows-arm64.exe` |
   | Linux | `blankcloud-linux-amd64` / `blankcloud-linux-arm64` (Raspberry Pi etc.) |
   | macOS | `blankcloud-darwin-arm64` (M1–M4) / `blankcloud-darwin-amd64` (Intel) |

2. Install [mpv](https://mpv.io/installation/) and [yt-dlp](https://github.com/yt-dlp/yt-dlp#installation). On Windows: `winget install mpv-player.mpv-CI.MSVC yt-dlp.yt-dlp`.
3. Run the file. To get the `blankcloud` / `bcd` commands, run it once with `--install`. The first-run wizard offers this too.

> Windows may show a SmartScreen warning because the file has no paid code-signing certificate. Click "More info", then "Run anyway". The source is open, and the binaries are built by GitHub Actions straight from this repository.

### From source

```bash
git clone https://github.com/MrSnowman169/BlankCloud && cd BlankCloud
go build -trimpath -ldflags "-s -w" -o blankcloud .
./blankcloud --install
```

Requires Go 1.27+.

## Run

```
blankcloud        or        bcd
```

On Windows the commands also work from **Win+R**: type `bcd`, press Enter.

On the first run:
1. Pick a language: **русский / українська / English**.
2. API keys. All are free and optional, and the wizard explains step by step where to get each one.
3. An offer to create the `blankcloud` / `bcd` commands.

## Features

### 🎵 Music sources
- **YouTube and YouTube Music.** Search, playback, playlist import, and import of a whole artist channel (`youtube.com/@artist`, `/channel/…`, `music.youtube.com/channel/…`).
- **SoundCloud.** Search (press `Tab` in the search bar), import of sets and user pages. No key needed.
- **Spotify.** Import playlists, albums and your **Liked Songs**:
  - public playlists and albums import **without any key**;
  - your private playlists and Liked need a free Client ID: browser login, no secret (PKCE).
  - Spotify doesn't allow third-party apps to stream audio, so tracks are found and played from YouTube automatically.
- Import **by link** (`I`): the app detects the service by itself.

### 〰 WAVE
Endless "more like this" radio:
- **`W` while playing**: a wave from the current track, playback isn't interrupted.
- **`W` on a selected track**: that track starts, then the wave.
- **`W` on a playlist**: a wave that follows the taste of the whole playlist. It starts from a random track and finds similar music from different tracks of the playlist. The playlist's own tracks don't repeat in the wave, only new music.
- No more than 2 tracks by the same artist in a row, and no more than 3 per batch.
- **Skipping within 20 seconds** means "not this". Two quick skips of an artist remove them from the wave.
- **♥ during the wave** saves the track to Liked, and the next batch is based on it.
- The wave drifts with you: new batches are seeded from tracks you listened to the end.
- Powered by YouTube Music radio. No keys or account needed.

### 💿 Cover art
- The ASCII cover **spins 360° around the vertical axis**, with perspective, a chrome glint and a darker mirrored back side.
- Colors come from the actual album art.
- `X` or a click on the cover switches between ASCII and a "pixel" mode with double resolution.
- Without art, an iridescent CD spins instead.
- On pause the spinning smoothly stops.
- Correct art for every track: YouTube, SoundCloud and Spotify album covers.

### 📂 Library
- **♥ Liked** (`F`) and your own playlists: create (`C`), add a track (`A` or right click), delete a track or playlist (`D`, with confirmation).
- Search results appear as a separate list at the top.
- Everything is stored locally in one small JSON file.

### ▶ Playback
- Pause, next and previous track, seek ±5 s, volume 0–130.
- **Shuffle** and **Repeat**: off / all / one.
- **Instant track switching**: the next track's stream is resolved in advance, so switching takes under a second instead of 5–10.
- Broken or removed tracks are skipped automatically.

### 🖱 Mouse
- Click selects, double click plays a track.
- Right click on a track: "add to playlist".
- Click the progress bar to seek, the volume bar to set the volume.
- The wheel over the player changes the volume; over the lists it scrolls them.
- Every player button and every hint at the bottom is clickable.

### 🎨 Look
- 5 themes (`T`): **chrome** (ice and chrome, default), **aqua** (iMac G3), **sunset** (peach), **mono**, **neon**.
- 3 languages (`L`): русский, українська, English.
- Works in Windows Terminal and in the **classic cmd.exe**. The old console gets a compatible symbol set, and the layout doesn't break.
- Titles are cleaned of invisible characters, emoji and broken combining letters, so they never break the layout.

### ⚡ Lightweight
- The player itself uses about **15 MB of RAM**, mpv about 30–40 MB while playing. Far less than the official clients.
- A single ~9 MB executable, no installers, no background services.
- Closing the window with X closes mpv too, so music never keeps playing invisibly.

## Controls

| Key | Action |
|---|---|
| `Space` | pause / play |
| `Enter` | open playlist / play track |
| `↑` `↓` / `j` `k` | navigate |
| `Tab` | playlists ↔ tracks |
| `n` / `p` | next / previous |
| `←` `→` | seek ±5 s |
| `+` / `-` | volume |
| `W` | wave |
| `s` / `r` | shuffle / repeat |
| `/` | search (`Tab`: YouTube ↔ SoundCloud) |
| `i` | import by link (playlist, album, channel, `liked`) |
| `c` | new playlist |
| `a` | add track to playlist |
| `f` | ♥ to Liked |
| `d` | delete track / playlist |
| `x` | cover: ASCII ↔ pixels |
| `t` | theme |
| `l` | language |
| `?` | help |
| `q` | quit |

Keys also work with a Cyrillic keyboard layout.

## Command line

```
blankcloud --setup       language and API keys again
blankcloud --install     blankcloud / bcd commands (+ Win+R on Windows)
blankcloud --uninstall   remove the commands (playlists and settings stay)
blankcloud --version
```

| Environment variable | Purpose |
|---|---|
| `BLANKCLOUD_HOME` | custom folder for settings and playlists (portable mode) |
| `BLANKCLOUD_MPV_ARGS` | extra mpv options, e.g. `--audio-device=…` |
| `BLANKCLOUD_COMPAT=1` | force the compatible symbol set |

Settings and playlists live in `%APPDATA%\blankcloud` on Windows, `~/.config/blankcloud` on Linux and `~/Library/Application Support/blankcloud` on macOS. API keys are stored **only on your computer**.

## FAQ

**YouTube stopped playing.** Update yt-dlp: `yt-dlp -U` or `winget upgrade yt-dlp.yt-dlp`. YouTube changes often, and yt-dlp keeps up quickly.

**Why does Spotify play from YouTube?** Spotify doesn't let third-party apps stream audio, so only track lists are taken from Spotify.

**Is this Python?** No, BlankCloud is written in Go. yt-dlp runs for a couple of seconds to get a track's stream link and then exits.

## License

[MIT](LICENSE)
