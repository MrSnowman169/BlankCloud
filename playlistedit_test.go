package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func zoneOf(t *testing.T, m *model, id string, v int) zone {
	t.Helper()
	m.View() // the zones are rebuilt on every frame
	for _, z := range m.zones {
		if z.id == id && z.v == v {
			return z
		}
	}
	t.Fatalf("no zone %s/%d", id, v)
	return zone{}
}

func mouseAt(m *model, z zone, a tea.MouseAction, b tea.MouseButton) {
	m.mouse(tea.MouseMsg{X: z.x0 + 1, Y: z.y0, Action: a, Button: b})
}

func titles(p *Playlist) string {
	var s []string
	for _, t := range p.Tracks {
		s = append(s, t.Title)
	}
	return strings.Join(s, ",")
}

func TestDragReorderAndMove(t *testing.T) {
	old := barTop
	barTop = false
	defer func() { barTop = old }()
	for _, style := range []string{"legacy", "zen"} {
		m := testModel(t, style, 140, 40)
		liked, road := m.lib.Playlists[0], m.lib.Playlists[1]
		m.focus = 1

		// One dragged down over Three: Two, Three, One
		mouseAt(m, zoneOf(t, m, "tr", 0), tea.MouseActionPress, tea.MouseButtonLeft)
		mouseAt(m, zoneOf(t, m, "tr", 1), tea.MouseActionMotion, tea.MouseButtonLeft)
		mouseAt(m, zoneOf(t, m, "tr", 2), tea.MouseActionMotion, tea.MouseButtonLeft)
		mouseAt(m, zoneOf(t, m, "tr", 2), tea.MouseActionRelease, tea.MouseButtonNone)
		if got := titles(liked); got != "Two,Three,One" {
			t.Fatalf("%s reorder: %s", style, got)
		}
		if m.drag != nil || m.trCur != 2 {
			t.Fatalf("%s: drag left over (%v), cursor %d", style, m.drag != nil, m.trCur)
		}
		lib := loadLibrary() // saved on drop
		if titles(lib.Playlists[0]) != "Two,Three,One" {
			t.Fatalf("%s: order not saved: %s", style, titles(lib.Playlists[0]))
		}

		// Two dropped on "Road": moved there
		m.lastID = "" // not a double click on the row pressed a moment ago
		mouseAt(m, zoneOf(t, m, "tr", 0), tea.MouseActionPress, tea.MouseButtonLeft)
		pl := zoneOf(t, m, "pl", 1)
		mouseAt(m, pl, tea.MouseActionMotion, tea.MouseButtonLeft)
		if m.drag == nil || m.drag.over != 1 {
			t.Fatalf("%s: Road not marked as the target", style)
		}
		mouseAt(m, pl, tea.MouseActionRelease, tea.MouseButtonNone)
		if titles(liked) != "Three,One" || titles(road) != "Four,Two" {
			t.Fatalf("%s move: %s / %s", style, titles(liked), titles(road))
		}

		// middle click: the delete question
		mouseAt(m, zoneOf(t, m, "tr", 1), tea.MouseActionPress, tea.MouseButtonMiddle)
		if m.input != inConfirm || !strings.Contains(m.buf, "One") {
			t.Fatalf("%s: middle click asks %q (input %d)", style, m.buf, m.input)
		}
		m.keyInput(tea.KeyMsg{Type: tea.KeyEnter})
		if titles(liked) != "Three" {
			t.Fatalf("%s delete: %s", style, titles(liked))
		}
	}
}

// a track dragged out of a list that is not yours is added, the list stays as it was
func TestDragFromSearchAdds(t *testing.T) {
	m := testModel(t, "legacy", 140, 40)
	m.showList(&Playlist{Name: "q [YTM]", Tracks: []Track{{Title: "S1"}, {Title: "S2"}}})
	mouseAt(m, zoneOf(t, m, "tr", 1), tea.MouseActionPress, tea.MouseButtonLeft)
	mouseAt(m, zoneOf(t, m, "tr", 0), tea.MouseActionMotion, tea.MouseButtonLeft)
	if titles(m.search) != "S1,S2" {
		t.Fatalf("search list reordered: %s", titles(m.search))
	}
	road := zoneOf(t, m, "pl", 2) // row 0 is the search list itself
	mouseAt(m, road, tea.MouseActionMotion, tea.MouseButtonLeft)
	mouseAt(m, road, tea.MouseActionRelease, tea.MouseButtonNone)
	if titles(m.lib.Playlists[1]) != "Four,S2" || titles(m.search) != "S1,S2" {
		t.Fatalf("add: %s / %s", titles(m.lib.Playlists[1]), titles(m.search))
	}
}

// the right-click picker: m switches to moving, a click on a playlist moves the track
func TestPickerMove(t *testing.T) {
	for _, style := range []string{"legacy", "zen", "cyber"} {
		m := testModel(t, style, 140, 40)
		m.focus = 1
		mouseAt(m, zoneOf(t, m, "tr", 0), tea.MouseActionPress, tea.MouseButtonRight)
		if m.input != inAddTo {
			t.Fatalf("%s: picker not open", style)
		}
		var moveBtn *zone
		m.View()
		for _, z := range m.zones {
			if z.id == "pickAct" && z.act == "move" {
				moveBtn = &z
			}
		}
		if moveBtn == nil {
			t.Fatalf("%s: no move button", style)
		}
		mouseAt(m, *moveBtn, tea.MouseActionPress, tea.MouseButtonLeft)
		if !m.pickMove || m.input != inAddTo {
			t.Fatalf("%s: move mode %v, input %d", style, m.pickMove, m.input)
		}
		mouseAt(m, zoneOf(t, m, "pick", 1), tea.MouseActionPress, tea.MouseButtonLeft)
		if titles(m.lib.Playlists[0]) != "Two,Three" || titles(m.lib.Playlists[1]) != "Four,One" {
			t.Fatalf("%s: %s / %s", style, titles(m.lib.Playlists[0]), titles(m.lib.Playlists[1]))
		}
	}
}

func TestMoveItem(t *testing.T) {
	ts := []Track{{Title: "a"}, {Title: "b"}, {Title: "c"}, {Title: "d"}}
	moveItem(ts, 0, 3)
	moveItem(ts, 3, 1)
	if got := titles(&Playlist{Tracks: ts}); got != "b,a,c,d" {
		t.Fatal(got)
	}
}
