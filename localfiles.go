package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Local audio files: `bcd song.flac`, `bcd ~/Music/Album`, a path typed into the
// search line, or a double click in the file manager once BlankCloud is registered
// for audio files (Settings → System). mpv plays the file as it is — FLAC, WAV, OGG,
// Opus, MP3, M4A and the rest are never re-encoded.

var audioExts = map[string]string{
	"flac": "audio/flac", "wav": "audio/x-wav", "ogg": "audio/ogg", "oga": "audio/ogg", "opus": "audio/ogg",
	"mp3": "audio/mpeg", "m4a": "audio/mp4", "aac": "audio/aac", "wma": "audio/x-ms-wma", "aiff": "audio/x-aiff",
	"aif": "audio/x-aiff", "ape": "audio/x-ape", "wv": "audio/x-wavpack", "mka": "audio/x-matroska",
	"alac": "audio/mp4", "dsf": "audio/x-dsf", "tta": "audio/x-tta", "ac3": "audio/ac3", "mpc": "audio/x-musepack",
}

func isAudioFile(p string) bool {
	_, ok := audioExts[strings.ToLower(strings.TrimPrefix(filepath.Ext(p), "."))]
	return ok
}

func isLocal(t Track) bool { return t.Source == "local" }

// expandPath: "~/Music/a.flac", "file:///home/…", quotes a file manager adds → a plain path
func expandPath(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"'`)
	if strings.HasPrefix(s, "file://") {
		if u, err := url.Parse(s); err == nil {
			s = u.Path
			if isWindows {
				s = strings.TrimPrefix(s, "/")
			}
		}
	}
	if s == "~" || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			s = filepath.Join(home, s[1:])
		}
	}
	// "Korn/1994\ -\ Korn": the macOS Terminal escapes spaces like this when a folder is
	// dragged in, and so does tab completion; inside quotes the shell keeps the backslashes
	if !isWindows && strings.Contains(s, `\`) {
		if _, err := os.Stat(s); err != nil {
			if u := shellUnescape(s); u != s {
				if _, err := os.Stat(u); err == nil {
					s = u
				}
			}
		}
	}
	return s
}

// shellUnescape: `1994\ -\ Korn` → `1994 - Korn` (a backslash keeps the next character as it is)
func shellUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// pathExists: the text is a file or a folder on this machine (not a search query)
func pathExists(s string) (string, bool) {
	if s == "" || len(s) > 4096 || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return "", false
	}
	p := expandPath(s)
	if !filepath.IsAbs(p) && !strings.ContainsAny(s, `/\`) {
		return "", false // a bare word is a search, even when a file of that name lies in the working folder
	}
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

// localTrack: the tags are read by mpv when the file starts; until then the name speaks
func localTrack(p string) Track {
	if a, err := filepath.Abs(p); err == nil {
		p = a
	}
	name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	t := Track{Title: sanitize(name), URL: p, Source: "local"}
	if i := strings.Index(name, " - "); i > 0 { // "Artist - Title"
		t.Artist, t.Title = sanitize(strings.TrimSpace(name[:i])), sanitize(strings.TrimSpace(name[i+3:]))
		if j := strings.IndexFunc(t.Artist, func(r rune) bool { return r < '0' || r > '9' }); j > 0 && j <= 3 && strings.HasPrefix(t.Artist[j:], ". ") {
			t.Artist = t.Artist[j+2:] // "03. Artist - Title"
		}
	}
	return t
}

// localTracks: files as given, folders with everything inside (sorted by path). A CUE sheet
// stands for its album image: the image's tracks are listed and the image itself is not.
func localTracks(paths []string) []Track {
	var out []Track
	seen := map[string]bool{}
	add := func(p string) {
		if a, err := filepath.Abs(p); err == nil {
			p = a
		}
		if !seen[p] && isAudioFile(p) {
			seen[p] = true
			out = append(out, localTrack(p))
		}
	}
	// readCue: the sheet's tracks; its images count as seen, so they are not listed again
	readCue := func(p string) []Track {
		if a, err := filepath.Abs(p); err == nil {
			p = a
		}
		if seen[p] {
			return nil
		}
		seen[p] = true
		_, ts, files := parseCue(p)
		for _, f := range files {
			if len(ts) > 0 { // a broken sheet: its image still plays as one file
				seen[f] = true
			}
		}
		return ts
	}
	for _, p := range paths {
		p = expandPath(p)
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !st.IsDir() {
			if isCueFile(p) {
				out = append(out, readCue(p)...)
			} else {
				add(p)
			}
			continue
		}
		var files []string
		filepath.WalkDir(p, func(f string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && len(files) < 5000 {
				files = append(files, f)
			}
			return nil
		})
		sort.Strings(files)
		cues := map[string][]Track{} // sheets first, so their images are known before the files are added
		for _, f := range files {
			if isCueFile(f) {
				cues[f] = readCue(f)
			}
		}
		for _, f := range files {
			if isCueFile(f) {
				out = append(out, cues[f]...)
			} else {
				add(f)
			}
		}
	}
	return out
}

func localPlaylist(paths []string) *Playlist {
	ts := localTracks(paths)
	if len(ts) == 0 {
		return nil
	}
	name := T("localFiles")
	if len(paths) == 1 {
		p := expandPath(paths[0])
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			name = filepath.Base(p)
		} else if album, _, _ := parseCue(p); isCueFile(p) && album != "" {
			name = album
		} else {
			name = filepath.Base(filepath.Dir(ts[0].URL))
		}
	}
	return &Playlist{Name: sanitize(name), Tracks: ts}
}

// missingPaths: the paths that are neither a file nor a folder here (shown as an error
// instead of starting silently with nothing to play)
func missingPaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		if _, err := os.Stat(expandPath(p)); err != nil {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return out
}

// looksLikePath: typed text that can only mean a place on disk ("/…", "~/…", "./…", "C:\…",
// "file://…"), so a mistyped path is reported and not sent to a web search. "AC/DC" stays a query.
func looksLikePath(s string) bool {
	s = strings.Trim(strings.TrimSpace(s), `"'`)
	for _, pre := range []string{"/", "~/", "~\\", "./", "../", ".\\", "..\\", "file://", "\\\\"} {
		if strings.HasPrefix(s, pre) {
			return true
		}
	}
	return len(s) > 2 && s[1] == ':' && (s[2] == '\\' || s[2] == '/') &&
		((s[0] >= 'a' && s[0] <= 'z') || (s[0] >= 'A' && s[0] <= 'Z'))
}

// openFilesMsg: files to show as a list and to start playing; missing: paths that were not found
type openFilesMsg struct {
	p       *Playlist
	missing []string
}

// evMeta: tags of the file mpv has just opened
type evMeta struct{ Title, Artist string }

// ---------- "open audio files with BlankCloud" ----------

// assocTarget: the installed copy when there is one (it survives updates), else the running file
func assocTarget() string {
	if commandsInstalled() {
		name := "blankcloud"
		if isWindows {
			name += ".exe"
		}
		return filepath.Join(installDir(), name)
	}
	return selfPath()
}

// terminalFor: how to start a terminal program from a desktop entry. Desktops without their
// own terminal setting (Hyprland, sway…) ignore Terminal=true, so the terminal is named outright.
func terminalFor() string {
	for _, t := range []struct{ bin, pre string }{
		{os.Getenv("TERMINAL"), " -e "}, {"kitty", " "}, {"foot", " "}, {"ghostty", " -e "}, {"alacritty", " -e "},
		{"wezterm", " start -- "}, {"konsole", " -e "}, {"gnome-terminal", " -- "}, {"kgx", " -- "}, {"ptyxis", " -- "},
		{"xfce4-terminal", " -x "}, {"tilix", " -e "}, {"xterm", " -e "},
	} {
		if t.bin == "" {
			continue
		}
		if p, err := exec.LookPath(t.bin); err == nil {
			return p + t.pre
		}
	}
	return ""
}

func assocMimes() []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range audioExts {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	for _, m := range []string{"audio/x-flac", "audio/mp3", "audio/x-mp3", "audio/x-m4a", "audio/wav", "audio/vnd.wave", "audio/x-vorbis+ogg", "audio/x-opus+ogg", "audio/x-flac+ogg", "audio/opus", "audio/vorbis", "audio/webm", "audio/x-aac"} {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

// listDur: how long a playlist or an album plays, "47:12" / "1:54:12" ("" when no track knows
// its length; a "+" at the end when only some of them do)
func listDur(tr []Track) string {
	sum, known, all := 0, 0, 0
	for _, t := range tr {
		if t.Kind != "" {
			continue
		}
		all++
		if t.Duration > 0 {
			sum += t.Duration
			known++
		}
	}
	if sum == 0 {
		return ""
	}
	s := fmtDur(float64(sum))
	if known < all {
		s += "+"
	}
	return s
}
