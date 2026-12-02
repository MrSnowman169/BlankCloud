package main

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Header of an opened artist / album / playlist: the avatar or cover as a
// small half-block picture next to the name, a short info line and the size.

const headH = 6 // rows of the header picture (12×12 sub-pixels)

type listArtMsg struct {
	url string
	c   *Cover
}

// listArtCmd loads the header picture of the shown list once
func (m *model) listArtCmd() tea.Cmd {
	pl := m.curList()
	if pl == nil || pl.Cover == "" {
		return nil
	}
	if _, ok := m.listArt[pl.Cover]; ok {
		return nil
	}
	if len(m.listArt) > 24 {
		m.listArt = map[string]*Cover{}
	}
	m.listArt[pl.Cover] = nil // pending
	u := pl.Cover
	return func() tea.Msg {
		c, err := fetchCover(u)
		if err != nil {
			c = nil
		}
		return listArtMsg{u, c}
	}
}

// viewListHead returns the header lines (empty when the list has none or there is no room)
func (m *model) viewListHead(pl *Playlist, iw, h int) []string {
	if pl.Kind == "" || h < 18 || iw < 36 {
		return nil
	}
	pic := m.listArt[pl.Cover]
	var img []string
	if pic != nil {
		img = strings.Split(pic.RenderFlat(headH*2, headH), "\n")
	} else { // still loading / no picture: an empty frame
		for i := 0; i < headH; i++ {
			img = append(img, stDeep(strings.Repeat("░", headH*2)))
		}
	}
	kind := map[string]string{"artist": "kindArtist", "album": "kindAlbum", "playlist": "kindPlaylist"}[pl.Kind]
	name := strings.TrimSuffix(pl.Name, " · "+T("kindArtist"))
	songs, releases := 0, 0
	for _, t := range pl.Tracks {
		switch t.Kind {
		case "":
			songs++
		case "album":
			releases++
		}
	}
	count := Tf("nTracks", strconv.Itoa(songs))
	if pl.Kind == "artist" {
		count = Tf("nReleases", strconv.Itoa(releases))
	}
	tw := iw - headH*2 - 3
	txt := []string{
		"",
		stDim.Render(strings.ToUpper(T(kind))),
		stA.Bold(true).Render(trunc(name, tw)),
		stText.Render(trunc(pl.Info, tw)),
		stDim.Render(trunc(count, tw)),
	}
	if len(m.back) > 0 {
		txt = append(txt, stDeep(trunc("Esc ← "+T("back"), tw)))
	}
	var out []string
	for i := 0; i < headH; i++ {
		t := ""
		if i < len(txt) {
			t = txt[i]
		}
		out = append(out, " "+img[i]+"  "+t)
	}
	return append(out, stDeep(strings.Repeat(G.H, iw)))
}
