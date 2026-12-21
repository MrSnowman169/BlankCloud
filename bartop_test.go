package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// testModel: a model with a small library, drawn W × H, without mpv
func testModel(t *testing.T, style string, W, H int) *model {
	t.Helper()
	t.Setenv("BLANKCLOUD_HOME", t.TempDir())
	setLang("en")
	initGlyphs()
	applyTheme("chrome")
	loadKeys(nil)
	lib := &Library{Playlists: []*Playlist{
		{Name: "♥ Liked", Tracks: []Track{{Title: "One", Artist: "A"}, {Title: "Two", Artist: "B"}, {Title: "Three", Artist: "C"}}},
		{Name: "Road", Tracks: []Track{{Title: "Four", Artist: "D"}}},
	}}
	m := newModel(&Config{Style: style, NoIntro: true}, lib)
	m.w, m.h = W, H
	return m
}

// --bar-top works in Zen too: the key hints are on the first rows, and a click on a
// hint still reaches it
func TestBarTopZen(t *testing.T) {
	old := barTop
	defer func() { barTop = old }()
	for _, H := range []int{18, 26, 40} {
		m := testModel(t, "zen", 120, H)
		barTop = false
		bottom := strings.Split(ansi.Strip(m.View()), "\n")
		if !strings.Contains(bottom[H-1], "settings") {
			t.Fatalf("H=%d: hints not at the bottom: %q", H, bottom[H-1])
		}
		barTop = true
		top := strings.Split(ansi.Strip(m.View()), "\n")
		if len(top) != H || !m.barRot {
			t.Fatalf("H=%d: %d rows, rotated=%v", H, len(top), m.barRot)
		}
		if !strings.Contains(top[1], "settings") || strings.Contains(top[H-1], "settings") {
			t.Fatalf("H=%d: hints not on top: %q / %q", H, top[1], top[H-1])
		}
		// click the "settings" hint where it is drawn now
		x := strings.Index(top[1], "settings")
		x = len([]rune(top[1][:x]))
		m.mouse(tea.MouseMsg{X: x, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if !m.settings {
			t.Fatalf("H=%d: the click on the top hint did not open the settings", H)
		}
	}
}
