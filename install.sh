#!/bin/sh
# BlankCloud installer for Linux / macOS
#   curl -fsSL https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.sh | sh
set -e
REPO="MrSnowman169/BlankCloud"
BIN="$HOME/.local/bin"

say()  { printf ' \033[38;2;143;211;255m%s\033[0m\n' "$*"; }
ok()   { printf ' \033[38;2;166;240;200m[ok] %s\033[0m\n' "$*"; }
warn() { printf ' \033[38;2;255;180;140m[!] %s\033[0m\n' "$*"; }
has()  { command -v "$1" >/dev/null 2>&1; }
SUDO=""; [ "$(id -u)" -ne 0 ] && has sudo && SUDO="sudo"

echo
say "BlankCloud :: digital music terminal :: installer"
echo

case "$(uname -s)" in
  Linux)  os=linux ;;
  Darwin) os=darwin ;;
  *) warn "unsupported OS: $(uname -s)"; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64)  arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  i386|i486|i586|i686|x86) arch=386 ;;   # 32-bit PCs (since 2.15)
  *) warn "unsupported CPU: $(uname -m)"; exit 1 ;;
esac
mkdir -p "$BIN"

# 1) mpv — plays the audio
if has mpv; then ok mpv; else
  say "installing mpv..."
  if   has apt-get; then $SUDO apt-get update -qq && $SUDO apt-get install -y -qq mpv
  elif has dnf;     then $SUDO dnf install -y mpv
  elif has pacman;  then $SUDO pacman -S --needed --noconfirm mpv
  elif has zypper;  then $SUDO zypper --non-interactive install mpv
  elif has apk;     then $SUDO apk add mpv
  elif has brew;    then brew install mpv
  else warn "install mpv with your package manager, then run this again"; fi
fi

# 2) yt-dlp — distro packages are often too old for YouTube, so take the official release binary
if has yt-dlp; then ok yt-dlp; else
  say "installing yt-dlp..."
  if [ "$os" = darwin ]; then
    if has brew; then brew install yt-dlp; else
      curl -fsSL https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos -o "$BIN/yt-dlp"; chmod +x "$BIN/yt-dlp"; fi
  else
    asset=yt-dlp_linux; [ "$arch" = arm64 ] && asset=yt-dlp_linux_aarch64
    [ "$arch" = 386 ] && asset=yt-dlp   # no 32-bit build of yt-dlp: the zipapp, it runs on python3
    curl -fsSL "https://github.com/yt-dlp/yt-dlp/releases/latest/download/$asset" -o "$BIN/yt-dlp"
    chmod +x "$BIN/yt-dlp"
  fi
fi

# 3) BlankCloud itself
url="https://github.com/$REPO/releases/latest/download/blankcloud-$os-$arch"
tmp="$(mktemp)"
say "downloading $url"
curl -fsSL "$url" -o "$tmp"
chmod +x "$tmp"
[ "$os" = darwin ] && xattr -d com.apple.quarantine "$tmp" 2>/dev/null || true
"$tmp" --install            # copies itself to ~/.local/bin/blankcloud + bcd
rm -f "$tmp"

# blankcloud --install already explains how to add ~/.local/bin to PATH when needed
case ":$PATH:" in
  *":$BIN:"*) echo; ok "run it:  blankcloud   (or  bcd)" ;;
esac
