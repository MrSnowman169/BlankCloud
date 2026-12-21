package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// fakeMPV: a Player whose commands are collected
func fakeMPV(t *testing.T, m *model) chan string {
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	m.player = &Player{conn: a}
	got := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(b)
		for sc.Scan() {
			got <- sc.Text()
		}
	}()
	return got
}

func waitLoad(t *testing.T, got chan string) string {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case l := <-got:
			if strings.Contains(l, "loadfile") {
				return l
			}
		case <-deadline:
			t.Fatal("no loadfile")
		}
	}
}

// a downloaded track plays from its file, from any playlist; "My downloads" lists it
func TestOfflinePlayback(t *testing.T) {
	m := testModel(t, "legacy", 120, 30)
	song := Track{Title: "Song", Artist: "A", URL: "https://www.youtube.com/watch?v=abcdefghijk", Source: "yt"}
	src := filepath.Join(t.TempDir(), "x.mp3")
	os.WriteFile(src, []byte("ID3 fake audio"), 0o644)
	old := downloadSave
	defer func() { downloadSave = old }()
	downloadSave = func(tr Track) (string, bool, error) { // what yt-dlp would bring: a copy of src
		return saveDesktopTrack(Track{Title: tr.Title, Artist: tr.Artist, URL: src, Source: "local", Duration: 0})
	}
	_, cmd := m.doAction("downloadTrack") // nothing selected, nothing playing
	if cmd != nil {
		t.Fatal("downloaded nothing at all?")
	}
	m.lib.Playlists[1].Tracks = append(m.lib.Playlists[1].Tracks, song)
	m.plCur, m.focus, m.trCur = 1, 1, 1
	_, cmd = m.doAction("downloadTrack")
	runCmd(m, cmd)
	// the saved key is the local copy's: register it under the song as a real download would
	downloadsMu.Lock()
	c, _ := readDownloads()
	for k, it := range c.Tracks {
		delete(c.Tracks, k)
		c.Tracks[downloadKey(song)] = it
	}
	writeDownloads(c)
	downloadsMu.Unlock()

	p := savedPlaybackPath(song)
	if p == "" || filepath.Dir(p) != downloadsDir() {
		t.Fatalf("saved path %q", p)
	}
	got := fakeMPV(t, m)
	other := &Playlist{Name: "Another", Tracks: []Track{{Title: "X", URL: "https://www.youtube.com/watch?v=zzzzzzzzzzz"}, song}}
	m.Update(tea.Msg(nil))
	m.playFrom(other, 1) // the same song in another playlist
	if l := waitLoad(t, got); !strings.Contains(l, filepath.Base(p)) {
		t.Fatalf("not played from the file: %s", l)
	}
	if savedPlaybackPath(Track{Title: "Song", URL: src, Source: "local"}) != "" {
		t.Fatal("a local file is not a download")
	}
	// the file gone (deleted by hand): back to the stream
	os.Remove(p)
	if savedPlaybackPath(song) != "" {
		t.Fatal("a missing file still counts")
	}
}

func TestMyDownloads(t *testing.T) {
	m := testModel(t, "legacy", 120, 30)
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")})
	if m.search != nil || !strings.Contains(m.status, "Download tracks on the PC first") {
		t.Fatalf("empty: %q", m.status)
	}
	src := filepath.Join(t.TempDir(), "b.mp3")
	os.WriteFile(src, []byte("data"), 0o644)
	if _, isNew, err := saveDesktopTrack(Track{Title: "B", Artist: "Z", URL: src, Source: "local"}); err != nil || !isNew {
		t.Fatalf("save: %v %v", isNew, err)
	}
	if _, isNew, _ := saveDesktopTrack(Track{Title: "B", Artist: "Z", URL: src, Source: "local"}); isNew {
		t.Fatal("saved twice")
	}
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")})
	if m.search == nil || m.search.Name != "My downloads" || len(m.search.Tracks) != 1 || m.search.Tracks[0].Source != "local" {
		t.Fatalf("my downloads: %+v", m.search)
	}
}
