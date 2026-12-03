### What's new in v1.00 / Что нового / Що нового

- 🔄 **Automatic updates**: at start-up BlankCloud downloads the newest release from GitHub, checks its SHA-256 and installs it; restart the player to run it. Turn it off in Settings (`Z` → Auto-update), or run `blankcloud --update` to install right now
- 💾 **Playlists survive** updates and reinstalls (they live in your user profile)
- 🗑 **Uninstall with a choice**: `blankcloud --uninstall` asks whether to delete playlists and settings too; `--uninstall --purge` deletes everything without asking
- 🔢 **New version numbers**: `1.00` — the first number is the main version, the last two are the update number (`1.01`, `1.02`…)
- Plus everything from v0.5.0: artist pages, karaoke, Pulsar, greetings, media keys, the adapted theme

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
