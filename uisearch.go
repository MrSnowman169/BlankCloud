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

// searchHint: the hint after the search text; with SUB and nothing typed, how to browse the server
func searchHint(src, buf string) string {
	if src == "sub" && buf == "" {
		return T("subBrowseHint")
	}
	return T("fSearchHint")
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

// openKind opens an artist page, an album or a playlist row as a list.
// Albums and playlists start playing from the first track right away.
func (m *model) openKind(t Track) tea.Cmd {
	if isSubRow(t) { // an artist / album / playlist of your Subsonic server
		m.busy = Tf("opening", sanitize(t.Title))
		return func() tea.Msg {
			p, play, err := openSubsonic(t)
			return openMsg{list: p, err: err, play: play}
		}
	}
	switch t.Kind {
	case "head":
		return nil
	case "artist":
		return m.openArtist(t.URL, t.Title, t.Cover)
	}
	m.busy = Tf("opening", sanitize(t.Title))
	return func() tea.Msg {
		p, err := openList(t)
		return openMsg{list: p, err: err, play: true}
	}
}

// openArtist shows an artist page; id may be empty → found by name; avatar from the search row
func (m *model) openArtist(id, name, avatar string) tea.Cmd {
	m.busy = Tf("opening", sanitize(name))
	return func() tea.Msg {
		if id == "" {
			var err error
			if id, _, err = findArtist(mainArtist(name)); err != nil {
				return openMsg{err: err}
			}
		}
		p, err := fetchArtist(id)
		if err != nil {
			return openMsg{err: err}
		}
		pl := p.playlist()
		if avatar != "" {
			pl.Cover = avatar
		}
		return openMsg{list: pl}
	}
}

// artistOfTrack: E — the artist page of the selected track, or of the playing one
func (m *model) artistOfTrack() tea.Cmd {
	if s := m.selTrack(); s != nil {
		if isSubRow(*s) && s.Kind == "artist" {
			return m.openKind(*s)
		}
		switch s.Kind {
		case "artist":
			return m.openArtist(s.URL, s.Title, s.Cover)
		case "", "album":
			return m.artistPage(*s)
		}
	}
	if np := m.nowPlaying(); np != nil {
		return m.artistPage(*np)
	}
	m.setStatus("· " + T("noArtistSel"))
	return nil
}

// trackArtistMsg: the discography arrived (or not) for a page opened with the known tracks
type trackArtistMsg struct {
	preview, page *Playlist
	err           error
}

// artistPage opens the page of a track's (first) artist. It opens at once with the
// artist's tracks you already have (the track itself, the queue, your playlists), and the
// discography takes their place when it has loaded; without the internet they stay.
// (2.20, after the pristenskiiMichail fork)
func (m *model) artistPage(t Track) tea.Cmd {
	if t.Artist == "" && t.AID == "" {
		m.setStatus("· " + T("noArtistSel"))
		return nil
	}
	name := sanitize(mainArtist(t.Artist))
	if name == "" {
		name = T("kindArtist")
	}
	preview := &Playlist{Name: name + " · " + T("kindArtist"), Kind: "artist", Info: Tf("opening", name)}
	seen := make(map[string]bool)
	want := normName(mainArtist(t.Artist))
	add := func(track Track) {
		if key := trackKey(track); track.Kind == "" && !seen[key] {
			seen[key] = true
			preview.Tracks = append(preview.Tracks, track)
		}
	}
	add(t)
	fromArtist := func(tracks []Track) {
		for _, track := range tracks {
			if (t.AID != "" && track.AID == t.AID) || (want != "" && normName(mainArtist(track.Artist)) == want) {
				add(track)
			}
		}
	}
	fromArtist(m.queue)
	for _, list := range m.lib.Playlists {
		fromArtist(list.Tracks)
	}
	m.showList(preview)
	return func() tea.Msg {
		id, err := artistOf(t)
		if err != nil {
			return trackArtistMsg{preview: preview, err: err}
		}
		p, err := fetchArtist(id)
		if err != nil {
			return trackArtistMsg{preview: preview, err: err}
		}
		return trackArtistMsg{preview: preview, page: p.playlist()}
	}
}

// gotArtist: the discography replaces the preview in place (also when it sits in the back stack)
func (m *model) gotArtist(msg trackArtistMsg) {
	msg.preview.Info = ""
	if msg.err == nil && msg.page != nil {
		*msg.preview = *msg.page
	}
	if m.curList() == msg.preview {
		m.move(0)
		if msg.err != nil {
			m.setStatus(errMsg(msg.err.Error()))
		}
	}
}

// searchLatest: "noize mc последний альбом" → the artist's newest album, playing.
// The artist page goes to the back stack, so Esc shows the whole discography.
func searchLatest(name, phrase string) (openMsg, bool) {
	id, _, err := findArtist(name)
	if err != nil {
		return openMsg{}, false
	}
	p, err := fetchArtist(id)
	if err != nil {
		return openMsg{}, false
	}
	al, ok := titled(p, phrase)
	if !ok {
		al, ok = newest(p)
	}
	if !ok {
		return openMsg{}, false
	}
	pl, err := openList(al)
	if err != nil || len(pl.Tracks) == 0 {
		return openMsg{}, false
	}
	return openMsg{list: pl, play: true, parent: p.playlist()}, true
}

// ---------- back stack of opened lists (Esc / Backspace) ----------

// backEntry: a whole view to come back to — the opened list (nil: just your
// playlists), where both columns stood and which of them had the focus (2.20, after
// the pristenskiiMichail fork)
type backEntry struct {
	search       *Playlist
	plCur, plOff int
	trCur, trOff int
	focus        int
}

func (m *model) rememberList() {
	m.back = append(m.back, backEntry{m.search, m.plCur, m.plOff, m.trCur, m.trOff, m.focus})
	if len(m.back) > 20 {
		m.back = m.back[1:]
	}
}

// showList puts an opened list (search results, artist, album) on top, remembering the view
// it covers
func (m *model) showList(p *Playlist) {
	m.rememberList()
	m.search = p
	m.plCur, m.plOff, m.trCur, m.trOff, m.focus = 0, 0, 0, 0, 1
	m.move(0)
}

// goBack returns to the previous view, both columns and the focus as they were
func (m *model) goBack() bool {
	n := len(m.back)
	if n == 0 {
		return false
	}
	e := m.back[n-1]
	m.back = m.back[:n-1]
	m.search, m.focus = e.search, e.focus
	m.plCur, m.plOff, m.trCur, m.trOff = e.plCur, e.plOff, e.trCur, e.trOff
	m.move(0)
	if list := m.curList(); list != nil {
		m.setStatus("← " + list.Name)
	}
	return true
}

// revealPlayback: a click on the title in Now Playing shows the track in the playlist it
// plays from (the open one, or the one the queue came from); otherwise, or for a click on
// the queue line, the queue itself opens with the track chosen. Esc comes back.
func (m *model) revealPlayback(showQueue bool) {
	t := m.nowPlaying()
	if t == nil {
		return
	}
	if !showQueue {
		for i, list := range m.lists() {
			if i != m.plCur && list.Name != m.qName {
				continue
			}
			for j, track := range list.Tracks {
				if track.Kind == "" && ((track.URL != "" && track.URL == t.URL) || trackKey(track) == trackKey(*t)) {
					if i != m.plCur {
						m.rememberList()
					}
					m.plCur, m.trCur, m.focus = i, j, 1
					m.move(0)
					return
				}
			}
		}
	}
	name := m.qName
	if name == "" {
		name = T("playingQueue")
	}
	m.showList(&Playlist{Name: name, Tracks: append([]Track{}, m.queue...)})
	m.trCur = m.qIdx
	m.move(0)
}

// kindTag: source tag for tracks, AR / AL / PL for artist, album and playlist rows
func kindTag(t Track) string {
	switch t.Kind {
	case "artist":
		return stB.Bold(true).Render("AR")
	case "album":
		return stA.Bold(true).Render("AL")
	case "playlist":
		return stA.Bold(true).Render("PL")
	}
	return srcTag(t.Source)
}

var spinSpeeds = []float64{0.1, 0.25, 0.5, 0.75, 1, 1.5, 2, 3, 5, 7.5, 10}

func spinSpeed(cfg *Config) float64 {
	if cfg.LowPerf {
		return 0 // the cover stays still
	}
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
