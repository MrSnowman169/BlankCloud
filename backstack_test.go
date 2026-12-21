package main

import "testing"

// Esc comes back to the view as it was: the list, where both columns stood, the focus
func TestBackKeepsBothColumnsAndFocus(t *testing.T) {
	for _, style := range []string{"legacy", "zen", "cyber"} {
		m := testModel(t, style, 140, 40)
		m.lib.Playlists[0].Tracks = append(m.lib.Playlists[0].Tracks, Track{Title: "Four"}, Track{Title: "Five"})
		m.plCur, m.focus, m.trCur = 0, 1, 3 // ♥ Liked, the tracks column, "Four"
		m.View()
		search := &Playlist{Name: "q [YTM]", Tracks: []Track{{Title: "S1"}, {Title: "S2"}, {Title: "S3"}}}
		m.showList(search)
		m.trCur = 2
		m.focus = 0 // walked over to the playlists column
		m.showList(&Playlist{Name: "Artist", Kind: "artist", Tracks: []Track{{Title: "A1"}}})
		if !m.goBack() {
			t.Fatalf("%s: no way back", style)
		}
		if m.search != search || m.trCur != 2 || m.focus != 0 || m.plCur != 0 {
			t.Fatalf("%s: back to the search: search=%v tr=%d focus=%d pl=%d", style, m.search == search, m.trCur, m.focus, m.plCur)
		}
		m.key(keyFor("esc"))
		if m.search != nil || m.curList() != m.lib.Playlists[0] || m.trCur != 3 || m.focus != 1 {
			t.Fatalf("%s: back to the library: search=%v list=%v tr=%d focus=%d", style, m.search != nil, m.curList().Name, m.trCur, m.focus)
		}
		if m.goBack() {
			t.Fatalf("%s: the stack is not empty", style)
		}
	}
}

// the second playlist stays chosen across a detour
func TestBackKeepsPlaylistColumn(t *testing.T) {
	m := testModel(t, "legacy", 140, 40)
	m.plCur, m.focus = 1, 0 // Road
	m.showList(&Playlist{Name: "x", Tracks: []Track{{Title: "S"}}})
	m.goBack()
	if m.curList() == nil || m.curList().Name != "Road" || m.focus != 0 {
		t.Fatalf("got %v focus %d", m.curList(), m.focus)
	}
}
