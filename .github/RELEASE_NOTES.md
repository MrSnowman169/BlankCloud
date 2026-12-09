### What's new in v2.14 / Что нового / Що нового

- 📱 **Playlists move from the computer to the phone again**: the phone said "the PC does not answer" when the computer had an empty playlist
- 🖱 The **‹ › arrows in the settings** take mouse clicks: the left half of the value goes back, the right half forward
- ▶️ A new track **no longer stays paused** when the last one was paused (the player showed PLAY but was silent)
- 🛠 Small fixes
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
