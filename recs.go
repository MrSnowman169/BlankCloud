package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Recommendations (2.20): two playlists at the bottom of the playlist column, opposite
// your own ones that fill it from the top:
//   - "For you": 20 tracks in the style of the last 20 you listened to;
//   - "You may like": 20 tracks by artists new to you.
//
// What you listened to (30 s or more, or to the end) goes into history.json in the
// data folder. The last 20 different tracks are the seeds: YouTube Music's radio of up
// to 8 of them (the same source as the wave) is read, and every track found gets a
// score — higher when it comes up in the radio of several seeds (that is what "the
// same style" means here), near the top of a radio and for recent seeds. Tracks you
// already heard or keep in your playlists are left out, no artist more than twice.
// "You may like" takes the best by artists that are neither in your history nor in
// your playlists; "For you" the best of the rest.
//
// They refresh in the background after every few listened tracks (and at start), are
// not saved with your library and cannot be edited (♥ twice saves a copy). Settings →
// Playback → Recommendations turns them off.

const (
	recSeeds     = 20 // the last tracks the recommendations follow
	recRadios    = 8  // radios read for one refresh
	recEach      = 20 // tracks in each of the two playlists
	recPerArt    = 2  // tracks of one artist in one playlist
	recMinPlay   = 30 // seconds of a track that make it "listened"
	recEvery     = 5  // listened tracks between two refreshes
	historyKeep  = 200
	recRetryWait = 10 * time.Minute
)

type playEntry struct {
	Track Track `json:"track"`
	At    int64 `json:"at"`
}

var historyMu sync.Mutex

func historyPath() string { return filepath.Join(dataDir(), "history.json") }

func loadHistory() []playEntry {
	historyMu.Lock()
	defer historyMu.Unlock()
	return readHistory()
}

func readHistory() []playEntry {
	var h []playEntry
	if b, err := os.ReadFile(historyPath()); err == nil {
		json.Unmarshal(b, &h)
	}
	return h
}

// recordPlay adds a listened track (not the same one twice in a row); true = added
func recordPlay(t Track) bool {
	if t.Kind != "" || t.Title == "" || isLocal(t) {
		return false
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	h := readHistory()
	if n := len(h); n > 0 && waveKey(h[n-1].Track) == waveKey(t) {
		return false
	}
	t.Info, t.Start, t.End = "", 0, 0
	h = append(h, playEntry{t, time.Now().Unix()})
	if len(h) > historyKeep {
		h = h[len(h)-historyKeep:]
	}
	b, err := json.Marshal(h)
	if err != nil {
		return false
	}
	tmp := historyPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) != nil {
		return false
	}
	return os.Rename(tmp, historyPath()) == nil
}

// recentSeeds: the last n different tracks, the newest first
func recentSeeds(h []playEntry, n int) []Track {
	seen := map[string]bool{}
	var out []Track
	for i := len(h) - 1; i >= 0 && len(out) < n; i-- {
		if k := waveKey(h[i].Track); !seen[k] {
			seen[k] = true
			out = append(out, h[i].Track)
		}
	}
	return out
}

// spread picks up to n of the seeds, evenly from the newest to the oldest
func spread(seeds []Track, n int) []Track {
	if len(seeds) <= n {
		return seeds
	}
	out := make([]Track, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, seeds[i*(len(seeds)-1)/(n-1)])
	}
	return out
}

type recCand struct {
	t     Track
	score float64
	hits  int
}

// recommend builds the two lists. fetch is the radio of a seed (fetchRadio); known are
// the tracks of your playlists.
func recommend(hist []playEntry, known []Track, fetch func(Track) ([]Track, error)) (similar, fresh []Track, err error) {
	seeds := recentSeeds(hist, recSeeds)
	if len(seeds) == 0 {
		return nil, nil, nil
	}
	picked := spread(seeds, recRadios)
	radios := make([][]Track, len(picked))
	errs := make([]error, len(picked))
	var wg sync.WaitGroup
	for i, s := range picked {
		wg.Add(1)
		go func(i int, s Track) {
			defer wg.Done()
			radios[i], errs[i] = fetch(s)
		}(i, s)
	}
	wg.Wait()

	heard, knownArt := map[string]bool{}, map[string]bool{}
	for _, e := range hist {
		heard[waveKey(e.Track)] = true
		knownArt[normName(mainArtist(e.Track.Artist))] = true
	}
	for _, t := range known {
		heard[waveKey(t)] = true
		knownArt[normName(mainArtist(t.Artist))] = true
	}
	cands := map[string]*recCand{}
	ok := 0
	for i, radio := range radios {
		if errs[i] != nil {
			continue
		}
		ok++
		weight := 1 + float64(len(picked)-i)/float64(len(picked)) // the newer the seed, the more it counts
		for p, t := range radio {
			k := waveKey(t)
			if t.Kind != "" || t.Title == "" || heard[k] {
				continue
			}
			c := cands[k]
			if c == nil {
				c = &recCand{t: t}
				cands[k] = c
			}
			c.hits++
			c.score += weight * (1 - 0.5*float64(p)/float64(max(1, len(radio))))
		}
	}
	if ok == 0 {
		for _, e := range errs {
			if e != nil {
				return nil, nil, e
			}
		}
	}
	all := make([]*recCand, 0, len(cands))
	for _, c := range cands {
		c.score *= float64(c.hits) // in the radio of several seeds = the same style
		all = append(all, c)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return waveKey(all[i].t) < waveKey(all[j].t)
	})
	used := map[string]bool{}
	take := func(want func(*recCand) bool) []Track {
		per := map[string]int{}
		var out []Track
		for _, c := range all {
			if len(out) == recEach {
				break
			}
			a := normName(mainArtist(c.t.Artist))
			if used[waveKey(c.t)] || per[a] >= recPerArt || !want(c) {
				continue
			}
			per[a]++
			used[waveKey(c.t)] = true
			out = append(out, c.t)
		}
		return out
	}
	fresh = take(func(c *recCand) bool { return !knownArt[normName(mainArtist(c.t.Artist))] })
	similar = take(func(*recCand) bool { return true })
	return similar, fresh, nil
}

// recLists: the two playlists of the bottom of the column (empty ones are not shown)
type recLists struct {
	forYou, mayLike *Playlist
}

func (r recLists) shown() []*Playlist {
	var out []*Playlist
	for i, p := range []*Playlist{r.forYou, r.mayLike} {
		if p != nil && len(p.Tracks) > 0 {
			p.Name = G.Star + " " + T([]string{"rec.forYou", "rec.mayLike"}[i]) // follows the language and the glyphs
			out = append(out, p)
		}
	}
	return out
}

// isRec: one of the two recommendation lists (known by pointer: a Kind would give them
// the picture header of an opened album)
func (m *model) isRec(p *Playlist) bool {
	return p != nil && (p == m.recs.forYou || p == m.recs.mayLike)
}

type recsMsg struct {
	similar, fresh []Track
	err            error
}

// refreshRecs: in the background; nil when they are off or already on the way
func (m *model) refreshRecs() tea.Cmd {
	if !m.cfg.RecsOn() || m.recsLoading {
		return nil
	}
	m.recsLoading, m.recsAt, m.recsPlays = true, time.Now(), 0
	var known []Track
	for _, p := range m.lib.Playlists {
		known = append(known, p.Tracks...)
	}
	return func() tea.Msg {
		s, f, err := recommend(loadHistory(), known, fetchRadio)
		return recsMsg{s, f, err}
	}
}

// gotRecs puts fresh recommendations in place; the cursor stays on the list it was on
func (m *model) gotRecs(msg recsMsg) {
	m.recsLoading = false
	if msg.err != nil || !m.cfg.RecsOn() {
		return // the old ones stay; the next listened tracks try again
	}
	cur := m.curList()
	if m.recs.forYou == nil {
		m.recs = recLists{&Playlist{}, &Playlist{}}
	}
	m.recs.forYou.Tracks, m.recs.mayLike.Tracks = msg.similar, msg.fresh
	m.keepCursorOn(cur)
}

// keepCursorOn: after the list of lists changed, the cursor goes back to p (or stays in range)
func (m *model) keepCursorOn(p *Playlist) {
	for i, x := range m.lists() {
		if x == p {
			m.plCur = i
			return
		}
	}
	m.plCur = max(0, min(m.plCur, len(m.lists())-1))
	if m.isRec(p) { // its list went empty
		m.trCur, m.trOff = 0, 0
	}
}

// listened: the playing track has played recMinPlay seconds (or to its end): into the
// history, and every recEvery of them the recommendations refresh
func (m *model) listened(t Track) tea.Cmd {
	if !m.cfg.RecsOn() || !recordPlay(t) {
		return nil
	}
	m.recsPlays++
	if m.recsPlays >= recEvery || (len(m.recs.shown()) == 0 && time.Since(m.recsAt) > recRetryWait) {
		return m.refreshRecs()
	}
	return nil
}

// recsOff: the setting was turned off — the two lists leave the column
func (m *model) recsOff() {
	cur := m.curList()
	m.recs = recLists{}
	m.keepCursorOn(cur)
}

// ownCount: lists() up to and including your own playlists (the search list on top, if any)
func (m *model) ownCount() int {
	n := len(m.lib.Playlists)
	if m.search != nil {
		n++
	}
	return n
}

// plLayout: which list goes in each of rows rows of the playlist column (-1 = empty
// row). Your playlists fill it from the top; the recommendations sit at its bottom.
// When everything does not fit, it is one list that scrolls, the recommendations last,
// after an empty row.
func (m *model) plLayout(rows int) []int {
	ls := m.lists()
	own := m.ownCount()
	nr := len(ls) - own
	if rows <= 0 {
		return nil
	}
	if nr > 0 && len(ls)+1 <= rows { // all fits: the recommendations pinned to the bottom
		m.plOff = 0
		out := make([]int, rows)
		for i := range out {
			out[i] = -1
		}
		for i := 0; i < own; i++ {
			out[i] = i
		}
		for i := 0; i < nr; i++ {
			out[rows-nr+i] = own + i
		}
		return out
	}
	// one scrolling list; with recommendations an empty row separates them
	var order []int
	for i := 0; i < own; i++ {
		order = append(order, i)
	}
	if nr > 0 {
		order = append(order, -1)
		for i := own; i < len(ls); i++ {
			order = append(order, i)
		}
	}
	pos := m.plCur
	if nr > 0 && m.plCur >= own {
		pos++ // past the separator
	}
	m.plOff = scroll(pos, m.plOff, rows)
	end := min(len(order), m.plOff+rows)
	return order[min(m.plOff, end):end]
}
