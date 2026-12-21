### What's new in v2.20 / Что нового / Що нового

- 🛰 **Browse your Subsonic / Navidrome server**: Enter in an empty **SUB** search shows its playlists, albums (newest, all, random) and artists; search finds artists and albums too
- 🖱 **Playlists by mouse**: drag a track to reorder, drop it on another playlist to move it, middle-click to delete; the right-click picker can move instead of copy
- 🔀 **Shuffle a playlist itself** (`M`, asks first), separate from the shuffle mode
- 🔊 **Even loudness between tracks** (EBU R128): Settings → Sound
- 🎛 **mpd server**: mpc, ncmpcpp, Cantata, M.A.L.P. and desktop widgets control BlankCloud on `127.0.0.1:6600` (Settings → Sound; off by default)
- 📂 **The LOC music folder** can be set in Settings, not only with `--music-dir`
- 🎨 **Adapted theme**: the color comes from a random spot of each cover, so it changes even within one album
- 🔝 **`--bar-top`** works in the **Zen** style too
- 📦 **Installers**: they check that mpv really got installed, know xbps (Void), emerge (Gentoo), eopkg (Solus) and Nix, try scoop on Windows, and say in big letters how to install mpv by hand if it did not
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
| `blankcloud-linux-amd64` / `-arm64` / `-386` | Linux (64-bit, ARM, 32-bit) |
| `blankcloud-darwin-arm64` / `-amd64` | macOS (Apple Silicon / Intel) |

📖 [English](https://github.com/MrSnowman169/BlankCloud#readme) · [Русский](https://github.com/MrSnowman169/BlankCloud/blob/main/README.ru.md) · [Українська](https://github.com/MrSnowman169/BlankCloud/blob/main/README.uk.md)
