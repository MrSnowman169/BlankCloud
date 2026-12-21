package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

// Your music library: the LOC search source looks through the music folders of this
// computer (the system's Music folder, or the one set with --music-dir or in the settings) by artist,
// album and file names, CUE sheet tracks included.

// userMusicDirs: the system's music folders that exist here
func userMusicDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var cands []string
	if !isWindows { // XDG_MUSIC_DIR from ~/.config/user-dirs.dirs (localized names like ~/Музыка)
		if f, err := os.Open(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "XDG_MUSIC_DIR="); ok {
					v = strings.ReplaceAll(strings.Trim(v, `"`), "$HOME", home)
					if v != home { // "$HOME" alone means the folder is switched off
						cands = append(cands, v)
					}
				}
			}
			f.Close()
		}
	}
	cands = append(cands, filepath.Join(home, "Music"), filepath.Join(home, "Музыка"), filepath.Join(home, "Музика"))
	var out []string
	seen := map[string]bool{}
	for _, d := range cands {
		if st, err := os.Stat(d); err == nil && st.IsDir() && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// musicDirs: the folders of --music-dir, else the system's music folders
func musicDirs(cfg *Config) []string {
	var out []string
	for _, d := range cfg.MusicDirs {
		if d = expandPath(d); d != "" {
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				out = append(out, d)
			}
		}
	}
	if len(cfg.MusicDirs) > 0 {
		return out
	}
	return userMusicDirs()
}

type libEntry struct {
	t   Track
	hay string // lower-case words to match: path inside the music folder, artist, title
}

// the index is kept for a while, so typing several searches in a row walks the disk once
var musicIndex struct {
	sync.Mutex
	key  string
	at   time.Time
	list []libEntry
}

const musicIndexMax = 100000 // files per index: a huge NAS share must not eat the memory

func buildMusicIndex(dirs []string) []libEntry {
	var out []libEntry
	for _, root := range dirs {
		var files []string
		filepath.WalkDir(root, func(f string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if f != root && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir // .git, .Trash and the like
				}
				return nil
			}
			if len(files) >= musicIndexMax {
				return filepath.SkipAll
			}
			if isAudioFile(f) || isCueFile(f) {
				files = append(files, f)
			}
			return nil
		})
		sort.Strings(files)
		rel := func(f string) string {
			if r, err := filepath.Rel(root, f); err == nil {
				return r
			}
			return f
		}
		inCue := map[string]bool{}
		var cueTs []libEntry
		for _, f := range files {
			if !isCueFile(f) {
				continue
			}
			album, ts, imgs := parseCue(f)
			if len(ts) == 0 {
				continue
			}
			for _, img := range imgs {
				inCue[img] = true
			}
			for _, t := range ts {
				cueTs = append(cueTs, libEntry{t, strings.ToLower(sanitize(rel(f) + " " + album + " " + t.Artist + " " + t.Title))})
			}
		}
		for _, f := range files {
			if isCueFile(f) || inCue[f] {
				continue
			}
			t := localTrack(f)
			out = append(out, libEntry{t, strings.ToLower(sanitize(rel(f) + " " + t.Artist + " " + t.Title))})
		}
		out = append(out, cueTs...)
	}
	return out
}

func musicLibrary(cfg *Config) ([]libEntry, error) {
	dirs := musicDirs(cfg)
	if len(dirs) == 0 {
		return nil, errors.New(T("noMusicDir"))
	}
	key := strings.Join(dirs, "\x00")
	musicIndex.Lock()
	defer musicIndex.Unlock()
	if musicIndex.key != key || time.Since(musicIndex.at) > 2*time.Minute {
		musicIndex.list, musicIndex.key, musicIndex.at = buildMusicIndex(dirs), key, time.Now()
	}
	return musicIndex.list, nil
}

// searchMusicLibrary: every word of the query must be in the path or the names
func searchMusicLibrary(cfg *Config, q string, n int) ([]Track, error) {
	lib, err := musicLibrary(cfg)
	if err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(sanitize(q)))
	if len(words) == 0 {
		return nil, nil
	}
	if n <= 0 || n > 1000 {
		n = 1000
	}
	var out []Track
	for _, e := range lib {
		ok := true
		for _, w := range words {
			if !strings.Contains(e.hay, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, e.t)
			if len(out) >= n {
				break
			}
		}
	}
	return out, nil
}

// setMusicDir: `blankcloud --music-dir ~/Music` (the folder is remembered); "-" goes back to
// the system's music folder
func setMusicDir(cfg *Config, arg string) string {
	msg, _ := applyMusicDir(cfg, arg)
	return msg
}

// applyMusicDir: the one check behind --music-dir and Settings → Music folder. A typed,
// pasted or dragged-in path (quotes, ~, file://, shell-escaped spaces) must be a folder;
// "" or "-" goes back to the system's one. ok: the config was changed and saved.
func applyMusicDir(cfg *Config, arg string) (string, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" || arg == "-" {
		cfg.MusicDirs = nil
		cfg.Save()
		if sys := userMusicDirs(); len(sys) > 0 {
			return Tf("musicDirAuto", strings.Join(sys, ", ")), true
		}
		return T("musicDirAutoNone"), true
	}
	p := expandPath(arg)
	if a, err := filepath.Abs(p); err == nil {
		p = a
	}
	st, err := os.Stat(p)
	if err != nil {
		return Tf("pathMissing", arg), false
	}
	if !st.IsDir() {
		return Tf("notMusicDir", p), false
	}
	cfg.MusicDirs = []string{p}
	cfg.Save()
	return Tf("musicDirSet", p), true
}

// ---- Settings → Music folder (LOC): the path typed in place ----

// curMusicDir: what the editing starts from, the folder set or else the system's one
func curMusicDir(cfg *Config) string {
	if len(cfg.MusicDirs) > 0 {
		return cfg.MusicDirs[0]
	}
	if d := userMusicDirs(); len(d) > 0 {
		return d[0]
	}
	return ""
}

func (m *model) openMusicDirEdit() {
	if !m.setEdit {
		m.setEdit, m.setBuf = true, curMusicDir(m.cfg)
	}
}

// musicDirKey: a key while the path is typed. Text is kept as it comes (Cyrillic, spaces,
// a folder dragged into the terminal arrives as one burst of runes)
func (m *model) musicDirKey(k tea.KeyMsg) {
	switch k.Type {
	case tea.KeyEsc:
		m.setEdit = false
	case tea.KeyEnter:
		if len(m.cfg.MusicDirs) == 0 && m.setBuf != "" && expandPath(m.setBuf) == curMusicDir(m.cfg) {
			m.setEdit = false // the system's folder left as it was: nothing to pin
			return
		}
		msg, ok := applyMusicDir(m.cfg, m.setBuf)
		if ok {
			m.setEdit = false
			m.setStatus(okMsg(msg))
		} else {
			m.setStatus(errMsg(msg))
		}
	case tea.KeyBackspace:
		if r := []rune(m.setBuf); len(r) > 0 {
			m.setBuf = string(r[:len(r)-1])
		}
	case tea.KeyCtrlU:
		m.setBuf = ""
	case tea.KeySpace:
		m.setBuf += " "
	case tea.KeyRunes:
		if k.Alt {
			return
		}
		for _, r := range k.Runes {
			if r >= 32 && r != 0x7f && !unicode.In(r, unicode.Cc, unicode.Cf) && len(m.setBuf) < 4096 {
				m.setBuf += string(r)
			}
		}
	}
}

// musicDirValue: the row's value in w cells; the end of a long path is what is kept
func (m *model) musicDirValue(editing bool, w int) string {
	if editing {
		tail := "  Enter · Esc"
		return stText.Render(truncLeft(m.setBuf, w-1-len(tail))) + stB.Render("█") + stDim.Render(tail)
	}
	if len(m.cfg.MusicDirs) > 0 {
		return stText.Render(truncLeft(strings.Join(m.cfg.MusicDirs, ", "), w))
	}
	sys := userMusicDirs()
	if len(sys) == 0 {
		return stDim.Render(trunc(T("s.musicDirNone"), w))
	}
	label := T("s.musicDirSys") + " "
	return stDim.Render(trunc(label, w)+" ") + stText.Render(truncLeft(strings.Join(sys, ", "), w-runewidth.StringWidth(label)))
}

// truncLeft: cuts the start off instead of the end, "…\Music\Rock" (spaces are kept as
// typed, so no sanitize: control characters never get into the text)
func truncLeft(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	for i := range r {
		if runewidth.StringWidth(string(r[i:])) <= w-1 {
			return "…" + string(r[i:])
		}
	}
	return "…"
}
