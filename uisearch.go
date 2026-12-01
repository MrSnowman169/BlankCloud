package main

import tea "github.com/charmbracelet/bubbletea"

// search-related UI helpers: sources, live library search, opening artists / albums

func defaultSource(cfg *Config) string {
	for _, s := range searchSources {
		if s == cfg.SearchSrc {
			return s
		}
	}
	return "ytm"
}

// setSource only switches the source; it becomes the default once a search is run with it
func (m *model) setSource(src string) {
	m.searchSrc = src
	m.liveLib()
}

// liveLib filters your own playlists on every keystroke when the LIB source is active
func (m *model) liveLib() {
	if m.input != inSearch || m.searchSrc != "lib" {
		return
	}
	if m.buf == "" {
		return
	}
	m.search = &Playlist{Name: m.buf + " [LIB]", Tracks: libFilter(m.lib.Playlists, m.buf)}
	m.plCur, m.plOff, m.trCur, m.trOff = 0, 0, 0, 0
}

// openKind opens an artist or album row from the search results as a list
func (m *model) openKind(t Track) tea.Cmd {
	m.busy = Tf("searching", sanitize(t.Title))
	return func() tea.Msg {
		var ts []Track
		var err error
		title := t.Title
		if t.Kind == "artist" {
			ts, err = openArtist(t.Title)
			title = t.Title + " · " + T("kindArtist")
		} else {
			ts, err = openAlbum(t)
			if t.Artist != "" {
				title = t.Artist + " — " + t.Title
			}
		}
		return openMsg{title, ts, err}
	}
}

// kindTag: source tag for tracks, AR / AL for artist and album rows
func kindTag(t Track) string {
	switch t.Kind {
	case "artist":
		return stB.Bold(true).Render("AR")
	case "album":
		return stA.Bold(true).Render("AL")
	}
	return srcTag(t.Source)
}

var spinSpeeds = []float64{0.1, 0.25, 0.5, 0.75, 1, 1.5, 2, 3, 5, 7.5, 10}

func spinSpeed(cfg *Config) float64 {
	if cfg.SpinSpeed <= 0 {
		return 1
	}
	return cfg.SpinSpeed
}

func stepSpeed(cur float64, d int) float64 {
	idx := 4
	for i, v := range spinSpeeds {
		if v <= cur+1e-9 {
			idx = i
		}
	}
	return spinSpeeds[max(0, min(len(spinSpeeds)-1, idx+d))]
}
