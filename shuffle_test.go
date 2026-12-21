package main

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestShufflePlaylistAsksAndSaves(t *testing.T) {
	m := testModel(t, "legacy", 140, 40)
	liked := m.lib.Playlists[0]
	for i := 4; i <= 12; i++ {
		liked.Tracks = append(liked.Tracks, Track{Title: "T" + strings.Repeat("x", i)})
	}
	before := titles(liked)
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("M")}) // Shift+M (M alone opens the download menu)
	if m.input != inConfirm || !strings.Contains(m.buf, "Liked") {
		t.Fatalf("no question: input %d %q", m.input, m.buf)
	}
	m.keyInput(tea.KeyMsg{Type: tea.KeyEsc}) // "no": nothing changes
	if titles(liked) != before {
		t.Fatal("shuffled without a yes")
	}
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Ь")}) // the same key on the Cyrillic layout
	m.keyInput(tea.KeyMsg{Type: tea.KeyEnter})
	after := titles(liked)
	if after == before {
		t.Fatal("order unchanged")
	}
	a, b := strings.Split(before, ","), strings.Split(after, ",")
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		t.Fatalf("tracks lost or doubled: %v / %v", a, b)
	}
	if m.shuffle {
		t.Fatal("the shuffle mode was switched on")
	}
	if titles(loadLibrary().Playlists[0]) != after {
		t.Fatal("new order not saved")
	}
}

func TestShuffleOnlyOwnLists(t *testing.T) {
	m := testModel(t, "legacy", 140, 40)
	m.showList(&Playlist{Name: "q [YTM]", Tracks: []Track{{Title: "S1"}, {Title: "S2"}}})
	m.doAction("shufflePl")
	if m.input != inNone || titles(m.search) != "S1,S2" {
		t.Fatalf("a search list was offered for shuffling (input %d)", m.input)
	}
}

// the dice may keep the order: a list of two or more still never comes back the same
func TestShuffleTracksAlwaysChanges(t *testing.T) {
	ts := []Track{{Title: "a"}, {Title: "b"}, {Title: "c"}}
	shuffleTracks(ts, func(n int) int { return n - 1 }) // j == i: no swaps at all
	if titles(&Playlist{Tracks: ts}) == "a,b,c" {
		t.Fatal("same order")
	}
	one := []Track{{Title: "a"}}
	shuffleTracks(one, func(n int) int { return 0 })
	if one[0].Title != "a" {
		t.Fatal("a single track changed")
	}
}
