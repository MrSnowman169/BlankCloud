### What's new in v2.20 / Что нового / Що нового

- ✦ **Recommendations**: **For you** (20 tracks in the style of the last 20 you listened to) and **You may like** (20 by artists new to you) at the bottom of the playlist column; they refresh by themselves; off in Settings → Player
- ⬇ **Downloads**: `M` opens the menu (track, playlist in its order, folder, my downloads, queue), `Shift+S` downloads the track at once; two at a time, nothing twice
- 📴 **Offline**: a downloaded track plays from its file from any playlist; **My downloads** lists them
- 📲 **Downloads to the phone over Wi-Fi** (`U`), playlists included, for the phone app of [pristenskiiMichail/BlankCloud-mobile](https://github.com/pristenskiiMichail/BlankCloud-mobile)
- 👆 **Clicks in Now Playing** (and karaoke): the title shows the track in its playlist, the artist opens their page, the playlist line opens the queue; `Esc` comes back
- 👤 **The artist page** opens at once with the tracks you have, while the discography loads
- ↩ **`Esc`** remembers both columns and the focus
- 🔳 **A big QR code** in its own window (`O` on the pairing screen); pairing picks the real network's address, skipping VPN, Hamachi, Docker, VirtualBox
- ♥ **Like is on `B`** (was `F`); `Shift+M` shuffles a playlist itself (`M` is the download menu now); keys you changed stay yours
- 🙏 The nine items above, from downloads to `B`, come from the fork of [pristenskiiMichail](https://github.com/pristenskiiMichail/BlankCloud)
- 🛰 **Browse your Subsonic / Navidrome server**: Enter in an empty **SUB** search shows its playlists, albums (newest, all, random) and artists; search finds artists and albums too
- 🖱 **Playlists by mouse**: drag a track to reorder, drop it on another playlist to move it, middle-click to delete; the right-click picker can move instead of copy
- 🔀 **Shuffle a playlist itself** (`Shift+M`, asks first), separate from the shuffle mode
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
