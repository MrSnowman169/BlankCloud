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
)

// Your music library: the LOC search source looks through the music folders of this
// computer (the system's Music folder, or the ones given with --music-dir) by artist,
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
	if arg == "" || arg == "-" {
		cfg.MusicDirs = nil
		cfg.Save()
		return Tf("musicDirAuto", strings.Join(userMusicDirs(), ", "))
	}
	p := expandPath(arg)
	if a, err := filepath.Abs(p); err == nil {
		p = a
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		return Tf("pathMissing", arg)
	}
	cfg.MusicDirs = []string{p}
	cfg.Save()
	return Tf("musicDirSet", p)
}
