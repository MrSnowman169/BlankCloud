package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// musicDirModel: the settings open on the Music folder row, with a home of its own (no
// system Music folder unless the test makes one)
func musicDirModel(t *testing.T) (*model, string) {
	t.Helper()
	m := testModel(t, "", 120, 40)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	m.key(keyFor(bindings["settings"])) // Z
	if !m.settings {
		t.Fatal("the settings key did not open the settings")
	}
	for i := 0; i < 200 && m.curSetRow().kind != "musicDir"; i++ {
		m.key(tea.KeyMsg{Type: tea.KeyDown})
	}
	if m.curSetRow().kind != "musicDir" {
		t.Fatal("no Music folder row in the settings")
	}
	return m, home
}

func typeText(m *model, s string) {
	for _, r := range s {
		if r == ' ' {
			m.key(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
		} else {
			m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
	}
}

func settingsText(m *model) string {
	return ansi.Strip(strings.Join(m.panelSettings(0, 0, 110, 36), "\n"))
}

func TestMusicDirSettings(t *testing.T) {
	m, _ := musicDirModel(t)
	if s := settingsText(m); !strings.Contains(s, "Music folder (LOC)") || !strings.Contains(s, "no system one found") {
		t.Fatalf("row not drawn:\n%s", s)
	}

	dir := filepath.Join(t.TempDir(), "Моя музыка")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "Artist - Song.mp3"), nil, 0o644)

	// Enter opens the editing; typed text, Cyrillic and spaces included, goes in as it is
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.setEdit {
		t.Fatal("Enter did not open the path editing")
	}
	m.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeText(m, dir+"xy")
	m.key(tea.KeyMsg{Type: tea.KeyBackspace})
	m.key(tea.KeyMsg{Type: tea.KeyBackspace})
	if m.setBuf != dir {
		t.Fatalf("buffer %q, want %q", m.setBuf, dir)
	}
	if s := settingsText(m); !strings.Contains(s, "Моя музыка") || !strings.Contains(s, "Folder path") {
		t.Fatalf("editing not drawn:\n%s", s)
	}
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setEdit || len(m.cfg.MusicDirs) != 1 || m.cfg.MusicDirs[0] != dir {
		t.Fatalf("edit=%v dirs=%q", m.setEdit, m.cfg.MusicDirs)
	}
	if !m.settings {
		t.Fatal("Enter closed the settings")
	}
	if c := loadConfig(); len(c.MusicDirs) != 1 || c.MusicDirs[0] != dir {
		t.Fatalf("config.json has %q", c.MusicDirs)
	}
	if s := settingsText(m); !strings.Contains(s, "Моя музыка") {
		t.Fatalf("the folder is not shown:\n%s", s)
	}
	if ts, err := searchMusicLibrary(m.cfg, "song", 10); err != nil || len(ts) != 1 {
		t.Fatalf("LOC search: %v %v", ts, err)
	}

	// the editing starts from the folder set; a missing path is an error and changes nothing
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setBuf != dir {
		t.Fatalf("editing starts from %q", m.setBuf)
	}
	typeText(m, "-gone")
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.setEdit || m.cfg.MusicDirs[0] != dir || !strings.Contains(m.status, "path not found") {
		t.Fatalf("missing path: edit=%v dirs=%q status=%q", m.setEdit, m.cfg.MusicDirs, m.status)
	}
	// a file is not a folder
	m.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeText(m, filepath.Join(dir, "Artist - Song.mp3"))
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.setEdit || m.cfg.MusicDirs[0] != dir || !strings.Contains(m.status, "not a folder") {
		t.Fatalf("file: edit=%v dirs=%q status=%q", m.setEdit, m.cfg.MusicDirs, m.status)
	}
	// Esc cancels, the folder stays
	m.key(tea.KeyMsg{Type: tea.KeyEsc})
	if m.setEdit || !m.settings || m.cfg.MusicDirs[0] != dir {
		t.Fatalf("Esc: edit=%v settings=%v dirs=%q", m.setEdit, m.settings, m.cfg.MusicDirs)
	}

	// a folder dragged into the terminal: one paste of runes, quoted
	dir2 := t.TempDir()
	os.WriteFile(filepath.Join(dir2, "Other - Tune.flac"), nil, 0o644)
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	m.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(`"` + dir2 + `"` + "\n"), Paste: true})
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setEdit || len(m.cfg.MusicDirs) != 1 || m.cfg.MusicDirs[0] != dir2 {
		t.Fatalf("pasted: edit=%v dirs=%q status=%q", m.setEdit, m.cfg.MusicDirs, m.status)
	}
	// the LOC index is keyed by the folders: the new one is searched at once
	if ts, _ := searchMusicLibrary(m.cfg, "tune", 10); len(ts) != 1 {
		t.Fatalf("the index did not pick up the new folder: %v", ts)
	}
	if ts, _ := searchMusicLibrary(m.cfg, "song", 10); len(ts) != 0 {
		t.Fatalf("the old folder is still searched: %v", ts)
	}

	// empty → the system's folder again
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	m.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setEdit || m.cfg.MusicDirs != nil {
		t.Fatalf("empty: edit=%v dirs=%q", m.setEdit, m.cfg.MusicDirs)
	}
	if c := loadConfig(); c.MusicDirs != nil {
		t.Fatalf("config.json still has %q", c.MusicDirs)
	}
}

// with a system Music folder: it is shown, and Enter on it untouched pins nothing; "-" goes back
func TestMusicDirSystem(t *testing.T) {
	m, home := musicDirModel(t)
	music := filepath.Join(home, "Music")
	os.MkdirAll(music, 0o755)
	// a long path keeps its end: "the system's: …\002\Music"
	if s := settingsText(m); !strings.Contains(s, "the system's: ") || !strings.Contains(s, filepath.Join(filepath.Base(home), "Music")) {
		t.Fatalf("system folder not shown:\n%s", s)
	}
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setBuf != music {
		t.Fatalf("editing starts from %q", m.setBuf)
	}
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setEdit || m.cfg.MusicDirs != nil {
		t.Fatalf("untouched: edit=%v dirs=%q", m.setEdit, m.cfg.MusicDirs)
	}
	m.cfg.MusicDirs = []string{t.TempDir()}
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	m.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeText(m, "-")
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.setEdit || m.cfg.MusicDirs != nil || !strings.Contains(m.status, music) {
		t.Fatalf("\"-\": edit=%v dirs=%q status=%q", m.setEdit, m.cfg.MusicDirs, m.status)
	}
}
