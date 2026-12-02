package main

import (
	"errors"
	"math/rand"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// WAVE — endless "more like this" radio, like "My Wave".
// Source: YouTube Music's own radio for a track (list=RDAMVM<videoId>),
// read through yt-dlp — no keys, no account. On top of it:
//   • no more than 2 tracks of one artist in a row
//   • skipping a track in the first 20 s twice → that artist leaves the wave
//   • ♥ during the wave → the next batch is seeded from that track
//   • batches are re-seeded from tracks you listened to the end, so it drifts with you

const (
	waveBatch     = 25 // tracks taken from one radio fetch
	waveLowWater  = 4  // fetch more when fewer tracks remain ahead
	waveSkipSecs  = 20
	waveArtistCap = 3 // max tracks of one artist per batch
)

type waveMsg struct {
	tracks []Track
	err    error
}

type waveState struct {
	on      bool
	loading bool
	seen    map[string]bool
	skips   map[string]int // artist → quick skips
	seeds   []Track        // preferred next seeds (liked during the wave, playlist tracks)
	done    []Track        // listened to the end
	chained bool           // started by the repeat mode "SIM" when the queue ran out
	resume  bool           // the queue already ended: start the first track of the next batch
}

var ytIDRe = regexp.MustCompile(`(?:v=|youtu\.be/|/shorts/)([A-Za-z0-9_-]{11})`)

func ytID(u string) string {
	if m := ytIDRe.FindStringSubmatch(u); m != nil {
		return m[1]
	}
	return ""
}

func waveKey(t Track) string {
	if id := ytID(t.URL); id != "" {
		return id
	}
	return strings.ToLower(t.Artist + "|" + t.Title)
}

func artistKey(t Track) string { return strings.ToLower(strings.TrimSpace(t.Artist)) }

// fetchRadio returns YouTube Music's radio for a seed track.
func fetchRadio(seed Track) ([]Track, error) {
	id := ytID(seed.URL)
	if id == "" { // Spotify / SoundCloud / query track → find it on YouTube first
		q := seed.Query
		if q == "" {
			q = seed.Artist + " " + seed.Title
		}
		_, es, err := ytdlpLimit("ytsearch1:"+q, 1)
		if err != nil {
			return nil, err
		}
		if len(es) == 0 {
			return nil, errors.New("no match")
		}
		id = es[0].ID
	}
	_, es, err := ytdlpLimit("https://music.youtube.com/watch?v="+id+"&list=RDAMVM"+id, 60)
	if err != nil {
		return nil, err
	}
	var out []Track
	for _, e := range es {
		if e.ID == "" || e.ID == id {
			continue
		}
		out = append(out, entryToTrack(e, "yt"))
	}
	return out, nil
}

func (m *model) waveFetch(seed Track) tea.Cmd {
	m.wv.loading = true
	return func() tea.Msg {
		ts, err := fetchRadio(seed)
		return waveMsg{ts, err}
	}
}

// toggleWave: W key / WAVE button
func (m *model) toggleWave() tea.Cmd {
	if m.wv.on {
		m.wv.on = false
		m.setStatus(T("waveOff"))
		return nil
	}
	m.wv = waveState{on: true, seen: map[string]bool{}, skips: map[string]int{}}

	// 1) something is playing → wave from it, without interrupting playback
	if np := m.nowPlaying(); np != nil && !m.loading {
		cur := *np
		m.queue, m.qIdx, m.history, m.qName = []Track{cur}, 0, nil, "WAVE"
		m.wv.seen[waveKey(cur)] = true
		m.setStatus(Tf("waveStart", cur.Title))
		return m.waveFetch(cur)
	}
	pl := m.curList()
	// 2) a track is selected → play it and wave from it
	if t := m.selTrack(); t != nil && t.Kind == "" {
		seed := *t
		m.queue, m.qIdx, m.history, m.qName = []Track{seed}, 0, nil, "WAVE"
		m.wv.seen[waveKey(seed)] = true
		m.setStatus(Tf("waveStart", seed.Title))
		return tea.Batch(m.start(), m.waveFetch(seed))
	}
	// 3) a playlist is selected → random track from it, other tracks become seeds
	if pl != nil && len(pl.Tracks) > 0 {
		var ts []Track
		for _, t := range pl.Tracks {
			if t.Kind == "" {
				ts = append(ts, t)
			}
		}
		if len(ts) == 0 {
			m.wv.on = false
			m.setStatus(T("waveNothing"))
			return nil
		}
		rand.Shuffle(len(ts), func(i, j int) { ts[i], ts[j] = ts[j], ts[i] })
		for _, t := range ts {
			m.wv.seen[waveKey(t)] = true // the wave brings NEW music, not the playlist again
		}
		m.wv.seeds = ts[1:min(len(ts), 21)]
		m.queue, m.qIdx, m.history, m.qName = []Track{ts[0]}, 0, nil, "WAVE"
		m.setStatus(Tf("wavePl", pl.Name))
		return tea.Batch(m.start(), m.waveFetch(ts[0]))
	}
	m.wv.on = false
	m.setStatus(T("waveNothing"))
	return nil
}

// waveRefill is called whenever a track starts
func (m *model) waveRefill() tea.Cmd {
	if !m.wv.on || m.wv.loading || len(m.queue)-m.qIdx-1 > waveLowWater {
		return nil
	}
	var seed Track
	switch {
	case len(m.wv.seeds) > 0:
		seed, m.wv.seeds = m.wv.seeds[0], m.wv.seeds[1:]
	case len(m.wv.done) > 0:
		seed = m.wv.done[len(m.wv.done)-1]
	default:
		seed = m.queue[m.qIdx]
	}
	return m.waveFetch(seed)
}

// waveAdd filters a radio batch and appends it to the queue
func (m *model) waveAdd(ts []Track) int {
	// a radio is dominated by the seed's artist: take at most waveArtistCap per artist per batch,
	// the rest stays unseen and can arrive with a later batch
	var pool []Track
	per := map[string]int{}
	for _, t := range ts {
		k, a := waveKey(t), artistKey(t)
		if m.wv.seen[k] || m.wv.skips[a] >= 2 || per[a] >= waveArtistCap {
			continue
		}
		per[a]++
		pool = append(pool, t)
		if len(pool) == waveBatch {
			break
		}
	}
	// order: never more than 2 tracks of one artist in a row; what can't be placed is dropped
	added := 0
	for len(pool) > 0 {
		pick := -1
		n := len(m.queue)
		for i, t := range pool {
			if n < 2 || !(artistKey(m.queue[n-1]) == artistKey(m.queue[n-2]) && artistKey(t) == artistKey(m.queue[n-1])) {
				pick = i
				break
			}
		}
		if pick < 0 {
			break
		}
		m.wv.seen[waveKey(pool[pick])] = true
		m.queue = append(m.queue, pool[pick])
		pool = append(pool[:pick], pool[pick+1:]...)
		added++
	}
	return added
}

// waveSkipped: quick skip = "not this", twice for an artist → drop the artist from the wave
func (m *model) waveSkipped() {
	if !m.wv.on || m.pos > waveSkipSecs || m.qIdx >= len(m.queue) {
		return
	}
	a := artistKey(m.queue[m.qIdx])
	if a == "" {
		return
	}
	m.wv.skips[a]++
	if m.wv.skips[a] < 2 {
		return
	}
	keep := m.queue[:m.qIdx+1]
	for _, t := range m.queue[m.qIdx+1:] {
		if artistKey(t) != a {
			keep = append(keep, t)
		}
	}
	m.queue = keep
}

func (m *model) waveFinished(t Track) {
	if !m.wv.on {
		return
	}
	m.wv.done = append(m.wv.done, t)
	if len(m.wv.done) > 10 {
		m.wv.done = m.wv.done[1:]
	}
}

func (m *model) waveLiked(t Track) {
	if m.wv.on {
		m.wv.seeds = append([]Track{t}, m.wv.seeds...)
	}
}

// chainWave: repeat mode "SIM" — when the album / playlist is about to end, it goes on
// as a wave of that list: similar tracks, seeded by the list itself, without the list again
func (m *model) chainWave() {
	if m.repeat != 3 || m.wv.on || m.shuffle || len(m.queue) == 0 || len(m.queue)-m.qIdx-1 > waveLowWater {
		return
	}
	m.wv = waveState{on: true, chained: true, seen: map[string]bool{}, skips: map[string]int{}}
	ts := append([]Track(nil), m.queue...)
	for _, t := range ts {
		m.wv.seen[waveKey(t)] = true
	}
	rand.Shuffle(len(ts), func(i, j int) { ts[i], ts[j] = ts[j], ts[i] })
	m.wv.seeds = ts[:min(len(ts), 20)]
	m.setStatus(okMsg(Tf("waveChain", m.qName)))
}
