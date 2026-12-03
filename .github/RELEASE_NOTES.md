### What's new in v1.01 / Что нового / Що нового

- 🎮 **Discord status is on by default**: "Listening to BlankCloud" with the cover, title, artist and timer, a random line for each track (ten, in your interface language) and a button to this project. Switch off the activity or only the phrases in Settings → Discord
- 🐢 **Low-perf mode** (Settings, off by default): no animations at all: the cover stays still, no color fades, no greeting or farewell, the visualizer freezes, the screen redraws less often
- 🔄 Automatic updates from 1.00 stay: the player checks GitHub at start and installs new versions by itself (switch off in Settings, or run `blankcloud --update`)
- 🔢 Version numbers: `1.01` — the first number is the main version, the last two are the update number

- Plus v1.00: automatic updates, playlists kept on uninstall (`--uninstall --purge` removes them), artist pages, karaoke, Pulsar, greetings, media keys, the adapted theme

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
