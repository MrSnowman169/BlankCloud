package main

import tea "github.com/charmbracelet/bubbletea"

// Search size (settings): 10 / 20 / 30 (default) / 40 / all.
// "All" shows a first batch and loads the next one while you scroll down.

var searchLimits = []int{10, 20, 30, 40, -1}

func searchLimit(cfg *Config) int {
	for _, v := range searchLimits {
		if v == cfg.SearchLimit {
			return v
		}
	}
	return 30
}

func stepLimit(cur, d int) int {
	i := 2
	for k, v := range searchLimits {
		if v == cur {
			i = k
		}
	}
	return searchLimits[((i+d)%len(searchLimits)+len(searchLimits))%len(searchLimits)]
}

const allBatch = 50 // YT / SC: tracks per batch in the "all" mode

// moreState: the search list that can grow
type moreState struct {
	list    *Playlist
	src, q  string
	token   string // YT Music: next page
	n       int    // YT / SC: how many were asked for so far
	loading bool
	done    bool
}

type moreMsg struct {
	list   *Playlist
	tracks []Track
	token  string
	err    error
}

// runSearch performs a search of one source with the configured size
func runSearch(cfg *Config, src, q string) tea.Msg {
	n := searchLimit(cfg)
	ask := n
	if n < 0 {
		ask = allBatch
	}
	var ts []Track
	var err error
	more := ""
	switch src {
	case "sc":
		ts, err = SearchSoundCloud(cfg, q, ask)
	case "yt":
		ts, err = SearchYouTube(cfg, q, ask)
	case "loc":
		ts, err = searchMusicLibrary(cfg, q, n)
	case "sub":
		ts, err = SearchSubsonic(q, n)
	default: // ytm, with plain YouTube as a fallback
		if name, phrase, ok := latestQuery(q); ok {
			if msg, ok := searchLatest(name, phrase); ok {
				return msg
			}
		}
		if ts, more, err = SearchYTM(q, n); err != nil || len(ts) == 0 {
			src = "yt"
			ts, err = SearchYouTube(cfg, q, ask)
		}
	}
	return searchMsg{q: q, src: src, tracks: ts, err: err, more: more, asked: ask}
}

// maybeMore: the cursor came close to the end of a growing search list → next batch
func (m *model) maybeMore() tea.Cmd {
	mo := m.more
	if mo == nil || mo.loading || mo.done || m.curList() != mo.list || m.trCur < len(mo.list.Tracks)-8 {
		return nil
	}
	mo.loading = true
	m.busy = T("loadingMore")
	cfg, list, src, q, token, n := m.cfg, mo.list, mo.src, mo.q, mo.token, mo.n+allBatch
	mo.n = n
	return func() tea.Msg {
		var ts []Track
		var err error
		next := ""
		switch src {
		case "ytm":
			var items []ytmItem
			items, next, err = ytmSongsMore(token)
			ts = songTracks(items)
		case "sc":
			ts, err = SearchSoundCloud(cfg, q, n)
		default:
			ts, err = SearchYouTube(cfg, q, n)
		}
		return moreMsg{list, ts, next, err}
	}
}

// addMore appends a new batch without the tracks already shown
func (m *model) addMore(msg moreMsg) {
	mo := m.more
	m.busy = ""
	if mo == nil || mo.list != msg.list {
		return
	}
	mo.loading = false
	if msg.err != nil {
		mo.done = true
		return
	}
	if !m.cfg.ShowJunk {
		msg.tracks = cleanResults(msg.tracks)
	}
	seen := map[string]bool{}
	for _, t := range mo.list.Tracks {
		seen[normWords(t.Artist)+"|"+normWords(t.Title)] = true
		seen[t.URL] = true
	}
	added := 0
	for _, t := range msg.tracks {
		k := normWords(t.Artist) + "|" + normWords(t.Title)
		if seen[k] || seen[t.URL] {
			continue
		}
		seen[k], seen[t.URL] = true, true
		mo.list.Tracks = append(mo.list.Tracks, t)
		added++
	}
	mo.token = msg.token
	if added == 0 || (mo.src == "ytm" && mo.token == "") {
		mo.done = true
	}
	m.setStatus(okMsg(Tf("found", len(mo.list.Tracks))))
}
