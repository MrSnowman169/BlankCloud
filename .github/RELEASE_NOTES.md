### What's new in v2.12 / Что нового / Що нового

- 🖼 **Four new interface styles** besides Legacy — **Retro**, **Cyberpunk**, **Zen**, **Cosmos**: each with its own layout, karaoke screen and start / exit animation. Settings → Interface style
- 📱 **Phone link**: the new Android app [BlankCloud-mobile](https://github.com/MrSnowman169/BlankCloud-mobile/releases) is a remote and a karaoke screen for the player. Settings → Link phone shows a QR code; API keys and playlists move to the phone by themselves
- ➡️ **Continue on the phone** (`h`): the track moves to the phone with its position, queue and wave, even if the app is closed at that moment
- ⏯ **Media keys on Linux** (MPRIS): play / pause, next, previous, and the desktop's media widget
- 🔗 Windows: Settings → Create a desktop shortcut
- 🎙 Karaoke looks further when the lyrics database holds only a one-line stub
- 🔄 Updates install by themselves, as before: start the player, or run `blankcloud --update`

If the phone cannot reach the computer, open port 47823 in the firewall (`sudo ufw allow 47823`); Windows asks about it by itself.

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
