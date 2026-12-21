package main

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// two downloads at a time, the same track once, the playlist kept in its order
// (after the pristenskiiMichail fork's test)
func TestDownloadQueueOrderAndDeduplication(t *testing.T) {
	m := testModel(t, "legacy", 120, 30)
	a := Track{Title: "One", URL: "https://example.invalid/one"}
	b := Track{Title: "Two", URL: "https://example.invalid/two"}
	c := Track{Title: "Three", URL: "https://example.invalid/three"}
	playlist := &Playlist{Name: "Test", Tracks: []Track{a, b, headRow("—"), c, a}}
	m.enqueueDownloads(playlist.Tracks, playlist)
	m.enqueueDownloads([]Track{b}, nil)
	q := &m.downloads
	if len(q.active) != 2 || len(q.pending) != 1 || len(q.history) != 3 {
		t.Fatalf("active=%d pending=%d unique=%d", len(q.active), len(q.pending), len(q.history))
	}
	if !strings.Contains(q.summary(80), "One") || !strings.Contains(q.summary(80), "1 queued") {
		t.Fatalf("summary %q", q.summary(80))
	}
	finish := func(job *downloadJob) {
		m.finishDownload(downloadFinishedMsg{job: job, savedKey: downloadKey(job.track), newFile: true})
	}
	finish(q.history[1]) // the second one ends first: the third takes its place
	if len(q.active) != 2 || len(q.pending) != 0 || q.history[2].state != downloadActive {
		t.Fatal("the next track did not take the free place")
	}
	finish(q.history[2])
	if c, _ := readDownloads(); len(c.Lists) != 0 {
		t.Fatal("the playlist was saved before all its tracks were there")
	}
	finish(q.history[0])
	if q.working() {
		t.Fatal("the queue did not drain")
	}
	catalog, err := readDownloads()
	if err != nil {
		t.Fatal(err)
	}
	got := catalog.Lists[downloadID(playlist.Name+"\x00")].Tracks
	want := []string{downloadKey(a), downloadKey(b), downloadKey(c), downloadKey(a)}
	if !slices.Equal(got, want) {
		t.Fatalf("playlist order: got %v, want %v", got, want)
	}
	if q.history[0].state != downloadSaved {
		t.Fatalf("state %q", q.history[0].state)
	}
}

// a failed track keeps the playlist out of the catalog and says why
func TestDownloadFailure(t *testing.T) {
	m := testModel(t, "legacy", 120, 30)
	a := Track{Title: "One", URL: "https://example.invalid/one"}
	p := &Playlist{Name: "P", Tracks: []Track{a}}
	m.enqueueDownloads(p.Tracks, p)
	job := m.downloads.history[0]
	m.finishDownload(downloadFinishedMsg{job: job, err: errString("boom")})
	if job.state != downloadFailed || !strings.Contains(m.status, "boom") {
		t.Fatalf("state %q status %q", job.state, m.status)
	}
	if c, _ := readDownloads(); len(c.Lists) != 0 {
		t.Fatal("a playlist with a failed track was saved")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// M opens the menu (1 = the selected track), Shift+S downloads the selected track at once;
// the progress and the queue window show in every style
func TestDownloadKeys(t *testing.T) {
	old := downloadSave
	defer func() { downloadSave = old }()
	var saved []string
	downloadSave = func(tr Track) (string, bool, error) {
		saved = append(saved, tr.Title)
		return downloadKey(tr), true, nil
	}
	for _, style := range []string{"legacy", "zen", "cyber", "retro", "cosmos"} {
		m := testModel(t, style, 140, 40)
		saved = nil
		m.focus, m.trCur = 1, 1
		m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
		if m.input != inDownload {
			t.Fatalf("%s: M did not open the menu", style)
		}
		if !strings.Contains(ansi.Strip(m.View()), "Playlist") {
			t.Fatalf("%s: the menu is not drawn", style)
		}
		_, cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
		if m.input != inNone || cmd == nil || !m.downloads.working() {
			t.Fatalf("%s: 1 did not start the download", style)
		}
		if !strings.Contains(ansi.Strip(m.View()), "Downloading") {
			t.Fatalf("%s: no progress on the screen", style)
		}
		runCmd(m, cmd)
		if len(saved) != 1 || saved[0] != "Two" || m.downloads.working() {
			t.Fatalf("%s: saved %v", style, saved)
		}
		m.trCur = 2
		_, cmd = m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("S")})
		runCmd(m, cmd)
		if len(saved) != 2 || saved[1] != "Three" {
			t.Fatalf("%s: Shift+S saved %v", style, saved)
		}
		m.openDownloadQueue()
		if v := ansi.Strip(m.View()); !strings.Contains(v, "Download queue") || !strings.Contains(v, "Three") {
			t.Fatalf("%s: queue window:\n%s", style, v)
		}
		m.key(keyFor("esc"))
		if m.downloads.visible {
			t.Fatalf("%s: Esc did not close the queue", style)
		}
	}
}

// runCmd runs a command and its batch synchronously, feeding the results back
func runCmd(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			runCmd(m, c)
		}
	case nil:
	default:
		_, next := m.Update(msg)
		if _, isTick := msg.(tickMsg); !isTick {
			runCmd(m, next)
		}
	}
}
