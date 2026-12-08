### What's new in v2.13 / Что нового / Що нового

- 📂 **Your own audio files**: `bcd track.flac` or `bcd ~/Music` plays files and whole folders; a path pasted into the search line works too. FLAC, WAV, OGG, Opus, MP3, M4A play as they are, tags are read
- 🖱 **Settings → Open audio files with BlankCloud**: a double click in the file manager starts the player (on Windows pick BlankCloud in "Open with" and tick "Always")
- 🎚 **Sound equalizer** in the settings: five bands and presets
- 🎨 The accent color is picked on a **palette**; every interface style has **its own Pulsar** (Settings → Visualizer: standard / Pulsar)
- 🖼 Local files show the **cover from their tags**; playlists and albums show their **total length**
- 🆕 A short **"What's new"** window once after an update, and Settings → Update history (2.13.1: the history can be cleared, the window is always shown)
- 📱 The phone app (BlankCloud-mobile 1.05) can **send a playlist to the computer**
- 🔄 Updates install by themselves, as before: start the player, or run `blankcloud --update`

### Install / Встановлення / Установка

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.ps1 | iex
```

**Linux / macOS:**
```bash
curl -fsSL https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.sh | sh
```

Or download the file for your system below and run it (`--install` adds the `blankcloud` / `bcd` commands).
Needs [mpv](https://mpv.io) and [yt-dlp](https://github.com/yt-dlp/yt-dlp); the one-line installers set them up for you.

| File | System |
|---|---|
| `blankcloud-windows-amd64.exe` | Windows |
| `blankcloud-windows-arm64.exe` | Windows on ARM |
| `blankcloud-linux-amd64` / `-arm64` | Linux |
| `blankcloud-darwin-arm64` / `-amd64` | macOS (Apple Silicon / Intel) |

📖 [English](https://github.com/MrSnowman169/BlankCloud#readme) · [Русский](https://github.com/MrSnowman169/BlankCloud/blob/main/README.ru.md) · [Українська](https://github.com/MrSnowman169/BlankCloud/blob/main/README.uk.md)
