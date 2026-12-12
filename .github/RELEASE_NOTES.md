### What's new in v2.15-beta / Что нового / Що нового

This is a **beta**, published as a pre-release: players on 2.14 do not update to it, and the one-line installers still install 2.14. To try it, download the file for your system below; `blankcloud --update` later moves you to the next stable release.

- 💿 **CUE sheets**: an album image (FLAC, WAV, APE, TTA…) with its `.cue` plays track by track, Windows-1251 sheets included
- 📂 **Your own music**: the new **LOC** search source looks through your music folder (`--music-dir PATH` to pick one)
- 🛰 **Subsonic / Navidrome** as the **SUB** search source: `blankcloud --subsonic` asks for the server, user and password and keeps only a salted token
- 🔝 **`--bar-top`** puts the status and key bar at the top (or Settings → Style → Status and key bar)
- 🌙 **Five new dark themes**: midnight, forest, ember, abyss, void
- 🧘 **Static** style: nothing moves but the visualizer (no start and exit animations, the cover does not spin)
- 🧩 **Style constructor** (Settings → Style): move and resize the columns and the cover, hide what you don't need; every change shows at once
- 🐧 **32-bit Linux** build: `blankcloud-linux-386`
- 🍏 **macOS**: a folder dragged into Terminal (`Korn/1994\ -\ Korn`) opens, and a path that does not exist now says "path not found" instead of searching the web
- ❓ README answers: why another player, what outputs the sound, mpd and MPRIS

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
