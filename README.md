<div align="center">

<img src="assets/icon.png" width="96" alt="BlankCloud icon">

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

<p align="center"><img src="docs/demo.gif" alt="“anxiety” by sadance on an endless WAVE. Halfway through, X turns the spinning ASCII cover into pixel art" width="900"><br><sub>“anxiety” by sadance on an endless WAVE. Halfway through, <code>X</code> turns the spinning ASCII cover into pixel art</sub></p>

### ✨ Click the cover — it becomes a picture

The spinning ASCII cover is only half of it: **click the cover or press `X`** and it turns into a real **pixel-art picture of the album cover**, in full color, still spinning in 3D. Click again to go back to ASCII.

<p align="center"><img src="docs/pixel.png" alt="Pixel-art mode: the actual album cover of “anxiety” (sadance), drawn with half-blocks" width="900"><br><sub>Pixel-art mode: the actual album cover of “anxiety” (sadance), drawn with half-blocks</sub></p>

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


<p align="center"><img src="docs/setup.png" alt="First run: language and optional free API keys" width="900"><br><sub>First run: language and optional free API keys</sub></p>

## Features

### 🎵 Music sources
- **Search in five places** (`/`, then `Tab` or a click switches the source):
  - **YTM** — YouTube Music, the default: clean studio songs with artist, album, length and album art, plus **artists and albums** at the top of the results. Enter on an artist (`AR`) opens their songs, on an album (`AL`) its tracklist. No key needed.
  - **YT** — regular YouTube videos (an optional free key makes it faster).
  - **SC** — SoundCloud, no key needed.
  - **SP** — Spotify catalog with Spotify's metadata; tracks play from YouTube. Needs a Spotify Client ID.
  - **LIB** — **your own library**: filters all your playlists instantly while you type, offline.
- **Junk filter** (on by default, switchable in `Z`): hides SoundCloud 30-second previews, karaoke / 8D / nightcore uploads, hour-long videos and duplicates of the same song.
- The source you search with is remembered as the default.
- **YouTube and YouTube Music import**: playlists and whole artist channels (`youtube.com/@artist`, `/channel/…`, `music.youtube.com/channel/…`).
- **SoundCloud import**: sets and user pages.
- **Spotify.** Import playlists, albums and your **Liked Songs**:
  - public playlists and albums import **without any key**;
  - your private playlists and Liked need a free Client ID: browser login, no secret (PKCE).
  - Spotify doesn't allow third-party apps to stream audio, so tracks are found and played from YouTube automatically.
- Import **by link** (`I`): the app detects the service by itself.


<p align="center"><img src="docs/search.png" alt="YouTube Music search: the artist on top (AR), then clean songs; all five sources in the search bar" width="900"><br><sub>YouTube Music search: the artist on top (<code>AR</code>), then clean songs; all five sources in the search bar</sub></p>

<p align="center"><img src="docs/import.png" alt="Import by link: I, paste a Spotify / YouTube / YT Music / SoundCloud link" width="900"><br><sub>Import by link: <code>I</code>, paste a Spotify / YouTube / YT Music / SoundCloud link</sub></p>

<p align="center"><img src="docs/library.png" alt="LIB: your own playlists, filtered live while you type" width="900"><br><sub><code>LIB</code>: your own playlists, filtered live while you type</sub></p>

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
- Rotation speed from ×0.1 to ×10 in the settings (`Z`).
- Correct art for every track: YouTube, SoundCloud and Spotify album covers.

### 📂 Library
- **♥ Liked** (`F`) and your own playlists: create (`C`), add a track (`A` or right click), delete a track or playlist (`D`, with confirmation).
- Search results appear as a separate list at the top.
- Everything is stored locally in one small JSON file.

### ▶ Playback
- Pause, next and previous track, seek ±5 s, volume 0–200 (above 100 is amplification — louder, but may distort).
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
- 6 themes (`T`): **chrome** (ice and chrome, default), **aqua** (iMac G3), **sunset** (peach), **mono**, **neon** and your own **custom** theme.
- **Settings screen (`Z`)**, every change applies live and is saved:
  - **custom theme, auto**: pick one accent color (`#RRGGBB`) and the app builds a matching palette for a dark terminal;
  - **custom theme, manual**: set all 8 colors yourself (accent, second accent, deep accent, text, dim text, buttons/frames, "playing", cover back side). Manual mode starts from the auto palette, so you only tweak what you want;
  - **language**;
  - **every key can be rebound**: Enter on an action, then press the new key. If the key is taken, the two actions swap. Bindings work on the Cyrillic layout too.
- 3 languages (`L`): русский, українська, English.
- **Own app icon**: the BlankCloud CD icon shows in the window title, the taskbar and Alt+Tab, so the player is easy to tell apart from other consoles (classic console window; Windows Terminal keeps its own icon).
- Settings also include the **cover spin speed** (×0.1 … ×10) and the **junk filter**; at the bottom — *Made by MrSnowman*.
- Works in Windows Terminal and in the **classic cmd.exe**. The old console gets a compatible symbol set, and the layout doesn't break.
- Titles are cleaned of invisible characters, emoji and broken combining letters, so they never break the layout.


<p align="center"><img src="docs/themes.png" alt="Themes: chrome · aqua · sunset · mono (switch with T)" width="900"><br><sub>Themes: chrome · aqua · sunset · mono (switch with <code>T</code>)</sub></p>

<p align="center"><img src="docs/settings.png" alt="Settings (Z): custom theme from one accent color, spin speed, junk filter, every key rebindable" width="900"><br><sub>Settings (<code>Z</code>): custom theme from one accent color, spin speed, junk filter, every key rebindable</sub></p>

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
| `/` | search (`Tab`: YTM → YT → SC → SP → LIB) |
| `i` | import by link (playlist, album, channel, `liked`) |
| `c` | new playlist |
| `a` | add track to playlist |
| `f` | ♥ to Liked |
| `d` | delete track / playlist |
| `x` | cover: ASCII ↔ pixels |
| `t` | theme |
| `l` | language |
| `?` | help |
| `z` | settings: theme, colors, language, keys |
| `q` | quit |

These are the defaults: **every key can be changed in the settings (`Z`)**. Keys also work with a Cyrillic keyboard layout.


<p align="center"><img src="docs/help.png" alt="Help screen: ?" width="900"><br><sub>Help screen: <code>?</code></sub></p>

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

### config.json

Everything the settings screen changes is stored in `config.json`, so it can also be edited by hand or shared:

```json
{
  "theme": "custom",
  "custom_theme": {
    "mode": "auto",
    "accent": "#FF8FB1"
  },
  "spin_speed": 2,
  "show_junk": false,
  "search_source": "ytm",
  "keys": { "wave": "v", "next": "right", "seekFwd": "." }
}
```

Action names for `keys`: `play` `next` `prev` `seekFwd` `seekBack` `volUp` `volDown` `wave` `shuffle` `repeat` `search` `import` `newPl` `like` `add` `delete` `art` `theme` `lang` `settings` `help` `focus` `quit`. Manual mode uses `"mode": "manual"` plus `"colors": {"a": "#…", "b": "#…", "c": "#…", "text": "#…", "dim": "#…", "deep": "#…", "play": "#…", "back": "#…"}`.

Settings and playlists live in `%APPDATA%\blankcloud` on Windows, `~/.config/blankcloud` on Linux and `~/Library/Application Support/blankcloud` on macOS. API keys are stored **only on your computer**.

## FAQ

**YouTube stopped playing.** Update yt-dlp: `yt-dlp -U` or `winget upgrade yt-dlp.yt-dlp`. YouTube changes often, and yt-dlp keeps up quickly.

**YouTube says “Sign in to confirm you're not a bot”.** YouTube temporarily limits an IP address that made too many requests. It usually lifts by itself within hours; SoundCloud keeps working meanwhile. Keeping yt-dlp up to date helps too.

**Why does Spotify play from YouTube?** Spotify doesn't let third-party apps stream audio, so only track lists are taken from Spotify.

**Is this Python?** No, BlankCloud is written in Go. yt-dlp runs for a couple of seconds to get a track's stream link and then exits.

## Contributing

Want to change the player or add a feature? See [CONTRIBUTING.md](CONTRIBUTING.md): how to build it, where things live in the code and how to send a pull request.

## License

[MIT](LICENSE)
