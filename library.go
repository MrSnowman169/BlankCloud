package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type Track struct {
	Title    string  `json:"t"`
	Artist   string  `json:"a,omitempty"`
	Duration int     `json:"d,omitempty"` // seconds
	URL      string  `json:"u,omitempty"` // playable page url (youtube / soundcloud)
	Query    string  `json:"q,omitempty"` // fallback search query (spotify imports)
	Cover    string  `json:"c,omitempty"`
	Source   string  `json:"s,omitempty"`  // yt | sc | sp
	SpID     string  `json:"sp,omitempty"` // spotify track id whose album art is not fetched yet
	Kind     string  `json:"k,omitempty"`  // "" track · "artist" · "album" · "playlist" (rows that open a list) · "head" (section title)
	AID      string  `json:"ai,omitempty"` // YouTube Music artist id (UC…) → artist page without a search
	Info     string  `json:"-"`            // extra text of album / playlist rows: year, "EP · 2025"
	Start    float64 `json:"st,omitempty"` // a track of a CUE sheet: where it starts in the album image, seconds
	End      float64 `json:"en,omitempty"` // … and where it ends (0 = the end of the file)
}

// isSegment: a CUE track, a piece of a bigger file
func (t Track) isSegment() bool { return t.Source == "local" && (t.Start > 0 || t.End > 0) }

func (t Track) Display() string {
	if t.Artist != "" {
		return t.Artist + " — " + t.Title
	}
	return t.Title
}

// PlayURL returns what mpv should open (mpv resolves it via yt-dlp).
func (t Track) PlayURL() string {
	if t.isSegment() {
		return segmentURL(t.URL, t.Start, t.End)
	}
	if t.Source == "sub" {
		return subsonicResolve(t.URL)
	}
	if t.URL != "" {
		return t.URL
	}
	q := t.Query
	if q == "" {
		q = t.Artist + " " + t.Title
	}
	return "ytdl://ytsearch1:" + q + " audio"
}

type Playlist struct {
	Name   string  `json:"name"`
	Origin string  `json:"origin,omitempty"`
	Tracks []Track `json:"tracks"`
	// header of an opened artist / album / playlist (not saved)
	Cover string `json:"-"` // avatar / cover url
	Info  string `json:"-"` // "1.1M subscribers", "Album · 2025 · 16 songs"
	Kind  string `json:"-"` // artist | album | playlist
}

type Library struct {
	Playlists []*Playlist `json:"playlists"`
}

func libPath() string { return filepath.Join(dataDir(), "library.json") }

func loadLibrary() *Library {
	l := &Library{}
	if b, err := os.ReadFile(libPath()); err == nil {
		json.Unmarshal(bytes.TrimPrefix(b, []byte(utf8BOM)), l)
	}
	if len(l.Playlists) == 0 {
		l.Playlists = []*Playlist{{Name: "♥ Liked"}}
	}
	return l
}

func (l *Library) Save() {
	b, _ := json.Marshal(l)
	tmp := libPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, libPath())
	}
}

// ---------- external deps ----------

func findBin(name, override string) string {
	if override != "" {
		return override
	}
	// note: on Windows this finds mpv.com before mpv.exe, and that is intended —
	// mpv.exe started directly switches to its GUI mode and crashes without a window
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	// winget installs mpv here without touching PATH sometimes
	if runtime.GOOS == "windows" {
		for _, p := range []string{
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", name+".exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "mpv", name+".exe"),
			filepath.Join(os.Getenv("USERPROFILE"), "scoop", "shims", name+".exe"),
		} {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		// fresh winget install: PATH not refreshed in this console yet
		pat := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Packages", "*", name+".exe")
		if m, _ := filepath.Glob(pat); len(m) > 0 {
			return m[0]
		}
		if m, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Packages", "*", "*", name+".exe")); len(m) > 0 {
			return m[0]
		}
	} else {
		// pip --user / pipx / manual installs that are not in PATH of a non-login shell,
		// a Nix profile, NixOS and Homebrew on Linux (where install.sh may have put mpv)
		home, _ := os.UserHomeDir()
		for _, p := range []string{filepath.Join(home, ".local", "bin", name), "/usr/local/bin/" + name, "/opt/homebrew/bin/" + name,
			filepath.Join(home, ".nix-profile", "bin", name), "/run/current-system/sw/bin/" + name, "/home/linuxbrew/.linuxbrew/bin/" + name} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func installHint(name string) string {
	switch runtime.GOOS {
	case "windows":
		return map[string]string{"mpv": "winget install mpv-player.mpv-CI.MSVC", "yt-dlp": "winget install yt-dlp.yt-dlp"}[name]
	case "darwin":
		return "brew install " + name
	}
	if name == "mpv" {
		return "sudo apt install mpv   (Fedora: sudo dnf install mpv from RPM Fusion · Arch: sudo pacman -S mpv · Void: sudo xbps-install -S mpv · Gentoo: sudo emerge media-video/mpv · Solus: sudo eopkg install mpv · Nix: nix-env -iA nixpkgs.mpv)"
	}
	// distro packages of yt-dlp are often months old and YouTube stops playing → take the release binary
	return "sudo curl -L https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux -o /usr/local/bin/yt-dlp && sudo chmod a+rx /usr/local/bin/yt-dlp\n" +
		T("ytdlpOld")
}

func checkDeps(verbose bool) bool {
	ok := true
	for _, n := range []string{"mpv", "yt-dlp"} {
		if findBin(n, "") == "" {
			ok = false
			fmt.Println(cB() + Tf("depMissing", n, installHint(n)) + cRst)
		} else if verbose {
			fmt.Println(cOK() + " [ok] " + n + cRst)
		}
	}
	return ok
}
