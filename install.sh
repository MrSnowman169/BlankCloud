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

# 1) mpv — plays the audio. A package manager saying "done" is not enough (Fedora keeps mpv
#    in RPM Fusion, a mirror can be down, sudo can be refused): it is checked afterwards.
mpv_ok() {
  has mpv || [ -x "$HOME/.nix-profile/bin/mpv" ] || [ -x /run/current-system/sw/bin/mpv ] ||
    [ -x /home/linuxbrew/.linuxbrew/bin/mpv ] || [ -x /opt/homebrew/bin/mpv ] || [ -x /usr/local/bin/mpv ]
}
install_mpv() {
  if   [ "$os" = darwin ] && has brew; then brew install mpv
  elif has apt-get;      then $SUDO apt-get update -qq && $SUDO apt-get install -y -qq mpv
  elif has dnf;          then $SUDO dnf install -y mpv
  elif has pacman;       then $SUDO pacman -S --needed --noconfirm mpv
  elif has zypper;       then $SUDO zypper --non-interactive install mpv
  elif has apk;          then $SUDO apk add mpv
  elif has xbps-install; then $SUDO xbps-install -Sy mpv                        # Void
  elif has emerge;       then $SUDO emerge --ask=n --noreplace media-video/mpv  # Gentoo (builds from source: takes a while)
  elif has eopkg;        then $SUDO eopkg install -y mpv                        # Solus
  elif has nix-env;      then nix-env -iA nixpkgs.mpv || nix-env -iA nixos.mpv  # Nix / NixOS, into your profile
  elif has nix;          then nix --extra-experimental-features 'nix-command flakes' profile install nixpkgs#mpv
  elif has brew;         then brew install mpv                                  # Homebrew on Linux
  else return 1; fi
}
# the command to give when it did not work, for the package manager of this system
mpv_hint() {
  if   [ "$os" = darwin ];   then echo "brew install mpv        (Homebrew: https://brew.sh)"
  elif has apt-get;          then echo "sudo apt install mpv"
  elif has dnf;              then echo "sudo dnf install mpv    (Fedora: enable RPM Fusion first, https://rpmfusion.org/Configuration)"
  elif has pacman;           then echo "sudo pacman -S mpv"
  elif has zypper;           then echo "sudo zypper install mpv"
  elif has apk;              then echo "sudo apk add mpv"
  elif has xbps-install;     then echo "sudo xbps-install -S mpv"
  elif has emerge;           then echo "sudo emerge media-video/mpv"
  elif has eopkg;            then echo "sudo eopkg install mpv"
  elif has nix-env || has nix; then echo "nix-env -iA nixpkgs.mpv   (NixOS: add mpv to environment.systemPackages)"
  elif has flatpak;          then echo "flatpak install flathub io.mpv.Mpv"
  else echo "your package manager's mpv package"; fi
}
MPV_MISSING=""
if mpv_ok; then ok mpv; else
  say "installing mpv..."
  install_mpv || warn "the package manager could not install mpv"
  hash -r 2>/dev/null || true
  if mpv_ok; then ok mpv; else MPV_MISSING=1; warn "mpv is still missing (see the end)"; fi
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

YTDLP_MISSING=""
if ! has yt-dlp && ! "$BIN/yt-dlp" --version >/dev/null 2>&1; then YTDLP_MISSING=1; fi

# blankcloud --install already explains how to add ~/.local/bin to PATH when needed
if [ -z "$MPV_MISSING" ]; then
  case ":$PATH:" in
    *":$BIN:"*) echo; ok "run it:  blankcloud   (or  bcd)" ;;
  esac
fi

# what did not install goes last and big, so it is not lost in the scrolling above
if [ -n "$MPV_MISSING$YTDLP_MISSING" ]; then
  bad() { printf ' \033[1;38;2;255;110;110m%s\033[0m\n' "$*"; }
  echo
  bad "=================================================================="
  if [ -n "$MPV_MISSING" ]; then
    bad " mpv is NOT installed: BlankCloud cannot play anything without it."
    bad " Install it yourself:"
    bad "     $(mpv_hint)"
    bad "   or see https://mpv.io/installation/"
  fi
  if [ -n "$YTDLP_MISSING" ]; then
    bad " yt-dlp does not run: YouTube and SoundCloud will not play."
    [ "$arch" = 386 ] && bad "   (the 32-bit yt-dlp needs python3: install python3)"
    bad "   https://github.com/yt-dlp/yt-dlp#installation"
  fi
  bad " BlankCloud itself is installed: start it with  blankcloud  afterwards."
  bad "=================================================================="
fi
