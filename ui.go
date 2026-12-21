package main

import (
	"fmt"
	"math"
	"math/rand"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// ---------------- messages ----------------

type tickMsg time.Time
type statusMsg string
type coverMsg struct {
	key, url string
	c        *Cover
	fixed    bool // url is newly found artwork → store it in the library
}
type searchMsg struct {
	q      string
	src    string
	tracks []Track
	err    error
	more   string // YT Music: token of the next page ("all" mode)
	asked  int    // how many tracks were asked for
}
type openMsg struct {
	list   *Playlist
	err    error
	play   bool      // album / playlist: start from the first track
	parent *Playlist // shown "under" this list (Esc goes back to it)
}
type importMsg struct {
	p   *Playlist
	err error
}
type resolved struct {
	url string
	at  time.Time
}
type resolvedMsg struct{ key, url string }

// clickable screen region, rebuilt on every frame
type zone struct {
	x0, y0, x1, y1 int // x1/y1 exclusive
	id             string
	v              int
	act            string
}

// ---------------- model ----------------

type inputKind int

const (
	inNone inputKind = iota
	inSearch
	inImport
	inNewPl
	inConfirm
	inAddTo
	inRename   // renaming one of your playlists (double right click)
	inDownload // the download menu (M): 1 track · 2 playlist · 3 folder · …
)

type model struct {
	cfg    *Config
	wv     waveState
	lib    *Library
	player *Player
	w, h   int

	focus        int // 0 playlists, 1 tracks
	plCur, plOff int
	trCur, trOff int
	search       *Playlist
	searchSrc    string
	back         []backEntry        // previously opened lists (Esc)
	more         *moreState         // "all" search mode: the list that loads more on scroll
	listArt      map[string]*Cover  // header pictures of opened lists (nil = loading)
	karaoke      bool               // ` : vinyl + lyrics on the whole screen
	anim         *animState         // start / exit animation in progress
	lyr          map[string]*lyrics // lyrics by track (nil = loading)

	queue     []Track
	qIdx      int
	qName     string
	history   []int
	shuffle   bool
	repeat    int // 0 off, 1 all, 2 one
	playing   bool
	paused    bool
	buffering bool
	loading   bool // between loadfile and file-loaded: ignore stale events of the old track
	pos, dur  float64
	vol       int
	errRun    int

	nextIdx      int
	resolved     map[string]resolved
	usedPrefetch bool

	cover    *Cover
	coverKey string
	fadeFrom Theme     // adapted theme: colors fade from this palette…
	fadeAt   time.Time // …since this moment (zero = no fade)
	angle    float64
	spin     float64
	artMode  int
	last     time.Time
	eq       [eqBars]float64
	bt       beatState

	input             inputKind
	buf               string
	pickCur           int
	pickMove          bool       // the picker moves the track instead of adding a copy
	drag              *dragState // a track is being dragged with the mouse (playlistedit.go)
	confirm           func()
	status            string
	statusAt          time.Time
	busy              string
	downloads         downloadQueue // downloads.go, download_queue.go
	sendAfterDownload bool          // U was pressed while downloading: send once the queue is empty

	recs        recLists  // recommendations at the bottom of the playlist column (recs.go)
	recsLoading bool      // a refresh is on the way
	recsAt      time.Time // when the last one started
	recsPlays   int       // tracks listened since
	heard       bool      // the playing track already counts as listened
	help        bool

	settings bool // Z screen
	setCur   int
	setOff   int
	pick     bool // the palette of a color is open
	pickID   string
	pickX    int
	pickY    int
	news     bool // the "what's new" window
	newsAll  bool // … opened from the settings: the last three releases
	setEdit  bool // typing a color
	setBuf   string
	capture  string // action waiting for its new key

	// layout + mouse
	zones      []zone
	barRot     bool    // this frame was drawn with the bar on top (--bar-top)
	nowOpt     nowOpts // how panelNow draws the cover (the style constructor)
	layEdit    bool    // the style constructor's editor is open
	laySel     int     // the object it has selected (layObjects)
	areas      []area  // where the wheel does what (rebuilt on every frame)
	leftW, plW int
	lastClick  time.Time
	lastID     string
	lastV      int

	// phone link (link.go)
	linkScreen           bool      // the QR code is on the screen
	linkImage            string    // the big QR picture (O), removed when the screen closes
	linkNotice           string    // why it did not open
	linkOpened           time.Time // when it opened: a key still held from opening it must not close it
	linkSeek             float64   // position to jump to once the track sent by the phone has loaded
	linkLyr              time.Time // the phone asked for lyrics at this moment
	linkQF, linkLF       string    // fingerprints of the queue and the library
	linkQRev, linkLibRev int
	linkHOAt             time.Time
	linkHO               int64
}

func newModel(cfg *Config, lib *Library) *model {
	return &model{cfg: cfg, lib: lib, vol: cfg.Volume, searchSrc: defaultSource(cfg), cover: defaultCover(),
		last: time.Now(), resolved: map[string]resolved{}, nextIdx: -1, listArt: map[string]*Cover{}, lyr: map[string]*lyrics{}, repeat: cfg.Repeat % 4, artMode: cfg.ArtMode % 2}
}

func tick() tea.Cmd {
	d := 66 * time.Millisecond
	if lowPerfOn {
		d = 250 * time.Millisecond // fewer redraws
	}
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tea.Batch(tick(), tea.SetWindowTitle(AppName)) }

// lists: the playlist column — an opened list on top, your playlists, the
// recommendations at the bottom (recs.go)
func (m *model) lists() []*Playlist {
	recs := m.recs.shown()
	if m.search == nil && len(recs) == 0 {
		return m.lib.Playlists
	}
	out := make([]*Playlist, 0, len(m.lib.Playlists)+len(recs)+1)
	if m.search != nil {
		out = append(out, m.search)
	}
	out = append(out, m.lib.Playlists...)
	return append(out, recs...)
}

func (m *model) curList() *Playlist {
	ls := m.lists()
	if m.plCur >= len(ls) {
		m.plCur = len(ls) - 1
	}
	if m.plCur < 0 {
		return nil
	}
	return ls[m.plCur]
}

func (m *model) isSearch(p *Playlist) bool { return p != nil && p == m.search }

func (m *model) setStatus(s string) { m.status, m.statusAt = sanitize(s), time.Now() }
func okMsg(s string) string         { return G.Star + " " + s }
func errMsg(s string) string        { return G.Err + " " + s }

// ---------------- playback ----------------

func (m *model) playFrom(p *Playlist, i int) tea.Cmd {
	if p == nil || i < 0 || i >= len(p.Tracks) {
		return nil
	}
	// artist / album rows of search results are not playable: queue only tracks
	m.queue = m.queue[:0]
	sel := p.Tracks[i]
	if sel.Kind != "" {
		return m.openKind(sel)
	}
	for _, t := range p.Tracks {
		if t.Kind == "" {
			if trackKey(t) == trackKey(sel) {
				i = len(m.queue)
			}
			m.queue = append(m.queue, t)
		}
	}
	m.qName = p.Name
	m.qIdx = i
	m.history = nil
	m.errRun = 0
	m.wv.on = false // picking a track from a list ends the wave
	return m.start()
}

func (m *model) start() tea.Cmd {
	if m.player == nil {
		m.setStatus(errMsg(T("mpvMissing")))
		return nil
	}
	t := m.queue[m.qIdx]
	m.usedPrefetch = false
	u := savedPlaybackPath(t) // downloaded: the file, with or without the internet
	if u == "" {
		u = t.PlayURL()
		if r, ok := m.resolved[trackKey(t)]; ok && time.Since(r.at) < 2*time.Hour {
			u, m.usedPrefetch = r.url, true
		}
	}
	m.player.SetTitle(t.Display())
	m.player.Load(u)
	m.playing, m.paused, m.buffering, m.loading = true, false, true, true
	m.pos, m.dur, m.heard = 0, float64(t.Duration), false
	m.chainWave()
	return tea.Batch(m.loadCover(t), m.prefetchNext(), m.waveRefill())
}

// pick the upcoming track now and resolve its stream URL in the background,
// so "next" / auto-advance starts instantly instead of waiting for yt-dlp.
func (m *model) prefetchNext() tea.Cmd {
	m.nextIdx = -1
	if len(m.queue) < 2 || m.repeat == 2 {
		return nil
	}
	switch {
	case m.shuffle:
		for m.nextIdx = m.qIdx; m.nextIdx == m.qIdx; {
			m.nextIdx = rand.Intn(len(m.queue))
		}
	case m.qIdx+1 < len(m.queue):
		m.nextIdx = m.qIdx + 1
	case m.repeat == 3: // the wave adds what comes next
		return nil
	default:
		m.nextIdx = 0
	}
	t := m.queue[m.nextIdx]
	if savedPlaybackPath(t) != "" { // it plays from its file: nothing to look up
		return nil
	}
	key := trackKey(t)
	if r, ok := m.resolved[key]; ok && time.Since(r.at) < 2*time.Hour {
		return nil
	}
	return func() tea.Msg {
		u, err := resolveStream(t)
		if err != nil {
			return nil
		}
		return resolvedMsg{key, u}
	}
}

func (m *model) loadCover(t Track) tea.Cmd {
	key := trackKey(t)
	if key == m.coverKey {
		return nil
	}
	m.coverKey = key
	if isLocal(t) { // the picture inside the file's tags, or cover.jpg next to it
		return func() tea.Msg {
			if c := localCover(t.URL); c != nil {
				return coverMsg{key: key, c: c}
			}
			return coverMsg{key: key, c: defaultCover()}
		}
	}
	needFix := t.SpID != "" || (t.Source == "sc" && t.Cover == "")
	if t.Cover == "" && !needFix {
		m.cover = defaultCover()
		m.coverChanged()
		return nil
	}
	return func() tea.Msg {
		u, fixed := t.Cover, false
		if needFix {
			if nu := oembedCover(t); nu != "" {
				u, fixed = nu, true
			}
		}
		if u == "" {
			return coverMsg{key: key, c: defaultCover()}
		}
		c, err := fetchCover(u)
		if err != nil {
			return coverMsg{key: key, c: defaultCover()}
		}
		return coverMsg{key: key, url: u, c: c, fixed: fixed}
	}
}

// remember found artwork everywhere the track appears, so it is fetched once
func (m *model) fixCover(key, u string) {
	fix := func(ts []Track) {
		for i := range ts {
			if trackKey(ts[i]) == key {
				ts[i].Cover, ts[i].SpID = u, ""
			}
		}
	}
	fix(m.queue)
	for _, p := range m.lists() {
		fix(p.Tracks)
	}
	m.lib.Save()
}

func (m *model) next(auto bool) tea.Cmd {
	if len(m.queue) == 0 {
		return nil
	}
	if auto && m.repeat == 2 {
		return m.start()
	}
	m.history = append(m.history, m.qIdx)
	if m.shuffle && len(m.queue) > 1 {
		n := m.nextIdx
		for n < 0 || n >= len(m.queue) || n == m.qIdx {
			n = rand.Intn(len(m.queue))
		}
		m.qIdx = n
	} else if m.qIdx+1 < len(m.queue) {
		m.qIdx++
	} else if m.repeat == 1 || !auto {
		m.qIdx = 0
	} else if m.repeat == 3 && m.wv.on && m.wv.loading {
		m.setStatus(okMsg(T("waveWait")))
		m.wv.resume = true // waveMsg starts the first new track
		return nil
	} else {
		m.playing = false
		m.setStatus(G.Stop + " " + T("queueEnd"))
		return nil
	}
	return m.start()
}

func (m *model) prev() tea.Cmd {
	if len(m.queue) == 0 || m.player == nil {
		return nil
	}
	if m.pos > 4 {
		m.player.SeekAbs(0)
		return nil
	}
	if n := len(m.history); n > 0 {
		m.qIdx = m.history[n-1]
		m.history = m.history[:n-1]
	} else if m.qIdx > 0 {
		m.qIdx--
	}
	return m.start()
}

func (m *model) nowPlaying() *Track {
	if !m.playing || m.qIdx >= len(m.queue) {
		return nil
	}
	return &m.queue[m.qIdx]
}

// ---------------- update ----------------

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case downloadPlaylistMsg:
		m.downloads.resolving--
		if msg.err != nil {
			m.setStatus(errMsg(msg.err.Error()))
			return m, m.startQueuedDownloads()
		}
		return m, m.enqueueDownloads(msg.list.Tracks, msg.list)
	case downloadFinishedMsg:
		return m, m.finishDownload(msg)
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		now := time.Time(msg)
		dt := now.Sub(m.last).Seconds()
		m.last = now
		m.syncPresence()
		m.syncMPRIS(now)
		m.syncLink(now)
		target := 2 * math.Pi / 8 * spinSpeed(m.cfg) // one turn per 8s at ×1
		if !m.playing {
			target = 2 * math.Pi / 24 * spinSpeed(m.cfg)
		} else if m.paused {
			target = 0
		}
		m.spin += (target - m.spin) * math.Min(1, dt*2.5)
		m.angle = math.Mod(m.angle+m.spin*dt, 2*math.Pi)
		if curStyle(m.cfg).still { // the Static style: the cover faces you and stays
			m.angle, m.spin = 0, 0
		}
		m.adaptTick(now)
		m.eqTick(now)
		var recs tea.Cmd
		if m.recsAt.IsZero() && m.cfg.RecsOn() { // at start, and when turned back on
			recs = m.refreshRecs()
		}
		return m, tea.Batch(tick(), m.maybeMore(), m.listArtCmd(), m.lyricsCmd(), m.animTick(), recs)
	case evLevel:
		m.onLevel(msg)
	case evMedia:
		return m.onMedia(msg)
	case evSkip:
		return m.onSkip(int(msg))
	case evLinkDo:
		cmd := msg.fn(m)
		close(msg.done)
		return m, cmd
	case evSeekTo:
		if m.player != nil && m.playing {
			if msg.rel {
				m.player.Seek(msg.sec)
			} else {
				m.player.SeekAbs(msg.sec)
			}
		}
	case evVolume:
		m.setVol(int(msg))
	case statusMsg:
		m.busy = sanitize(string(msg))
	case coverMsg:
		if msg.key == m.coverKey {
			m.cover = msg.c
			m.coverChanged()
		}
		if msg.fixed {
			m.fixCover(msg.key, msg.url)
		}
	case resolvedMsg:
		if len(m.resolved) > 64 {
			m.resolved = map[string]resolved{}
		}
		m.resolved[msg.key] = resolved{msg.url, time.Now()}
	case evProp:
		if m.loading && (msg.Name == "time-pos" || msg.Name == "duration") {
			break // still the previous track's values
		}
		switch msg.Name {
		case "time-pos":
			if v, ok := msg.Data.(float64); ok {
				m.pos = v
				m.buffering = false
				if !m.heard && m.qIdx < len(m.queue) && (v >= recMinPlay || (m.dur > 0 && v >= m.dur-1)) {
					m.heard = true // listened: for the recommendations
					return m, m.listened(m.queue[m.qIdx])
				}
			}
		case "duration":
			if v, ok := msg.Data.(float64); ok && v > 0 {
				m.dur = v
			}
		case "pause":
			if v, ok := msg.Data.(bool); ok {
				m.paused = v
			}
		case "volume":
			if v, ok := msg.Data.(float64); ok {
				m.vol = int(v + 0.5)
			}
		case "paused-for-cache":
			if v, ok := msg.Data.(bool); ok {
				m.buffering = v
			}
		}
	case evStart:
		m.errRun = 0
		m.loading = false
		if m.player != nil && m.qIdx >= 0 && m.qIdx < len(m.queue) && isLocal(m.queue[m.qIdx]) {
			m.player.sendReq(metaReq, "get_property", "metadata")
		}
		if m.linkSeek > 0 && m.player != nil {
			m.player.SeekAbs(m.linkSeek)
			m.linkSeek = 0
		}
	case evEnd:
		switch msg.Reason {
		case "eof":
			if m.loading {
				break // old track ending after we already switched
			}
			m.waveFinished(m.queue[m.qIdx])
			var heard tea.Cmd
			if !m.heard { // a short track played to its end
				m.heard = true
				heard = m.listened(m.queue[m.qIdx])
			}
			return m, tea.Batch(heard, m.next(true))
		case "error":
			if m.usedPrefetch && m.playing { // pre-resolved link expired → resolve again
				t := m.queue[m.qIdx]
				delete(m.resolved, trackKey(t))
				m.usedPrefetch = false
				m.player.Load(t.PlayURL())
				break
			}
			m.errRun++
			m.setStatus(errMsg(Tf("playFail", m.queue[m.qIdx].Display())))
			if m.errRun < 4 {
				return m, m.next(true)
			}
			m.playing = false
		}
	case waveMsg:
		m.wv.loading = false
		if !m.wv.on {
			break
		}
		if msg.err != nil {
			m.setStatus(errMsg(Tf("waveFail", msg.err.Error())))
			break
		}
		wasEnd := m.nextIdx < 0
		m.waveAdd(msg.tracks)
		if m.wv.resume {
			m.wv.resume = false
			if m.qIdx+1 < len(m.queue) {
				m.history = append(m.history, m.qIdx)
				m.qIdx++
				return m, m.start()
			}
		}
		m.setStatus(okMsg(Tf("waveOn", len(m.queue)-m.qIdx-1)))
		if wasEnd || len(m.queue)-m.qIdx-1 <= waveLowWater {
			return m, tea.Batch(m.prefetchNext(), m.waveRefill())
		}
	case trackArtistMsg:
		m.gotArtist(msg)
	case recsMsg:
		m.gotRecs(msg)
	case openMsg:
		defer debug.FreeOSMemory()
		m.busy = ""
		if msg.err != nil {
			m.setStatus(errMsg(msg.err.Error()))
			break
		}
		if msg.parent != nil {
			m.showList(msg.parent)
		}
		m.showList(msg.list)
		if msg.play {
			cmd := m.playFrom(m.search, 0)
			m.setStatus(okMsg(Tf("playingList", msg.list.Name, len(msg.list.Tracks))))
			return m, cmd
		}
		m.setStatus(okMsg(Tf("found", len(msg.list.Tracks))))
	case searchMsg:
		defer debug.FreeOSMemory() // search responses are big JSON documents; return that memory to the OS
		m.busy = ""
		if msg.err != nil {
			m.setStatus(errMsg(Tf("searchErr", msg.err.Error())))
			break
		}
		src := srcLabel[msg.src]
		if !m.cfg.ShowJunk && msg.src != "lib" && msg.src != "loc" && msg.src != "sub" { // your own music is never junk
			msg.tracks = cleanResults(msg.tracks)
		}
		m.showList(&Playlist{Name: msg.q + " [" + src + "]", Tracks: msg.tracks})
		m.more = nil
		if searchLimit(m.cfg) < 0 && (msg.more != "" || ((msg.src == "yt" || msg.src == "sc") && len(msg.tracks) >= msg.asked*3/4)) {
			m.more = &moreState{list: m.search, src: msg.src, q: msg.q, token: msg.more, n: msg.asked}
		}
		m.setStatus(okMsg(Tf("found", len(msg.tracks))))
	case openFilesMsg:
		if msg.p == nil {
			if len(msg.missing) > 0 {
				m.setStatus(errMsg(Tf("pathMissing", sanitize(trunc(msg.missing[0], 200)))))
			} else {
				m.setStatus(errMsg(T("noAudio")))
			}
			break
		}
		m.showList(msg.p)
		m.more = nil
		cmd := m.playFrom(msg.p, 0)
		if len(msg.missing) > 0 { // some of the given paths were found, some were not
			m.setStatus(errMsg(Tf("pathMissing", sanitize(trunc(msg.missing[0], 200)))))
		}
		return m, cmd
	case evMeta: // tags of a local file replace what its name said
		// a CUE track keeps the sheet's names: the image's tags name the whole album
		if m.qIdx >= 0 && m.qIdx < len(m.queue) && isLocal(m.queue[m.qIdx]) && !m.queue[m.qIdx].isSegment() && msg.Title != "" {
			t := &m.queue[m.qIdx]
			old := trackKey(*t)
			t.Title = sanitize(trunc(msg.Title, 300))
			if msg.Artist != "" {
				t.Artist = sanitize(trunc(msg.Artist, 300))
			}
			if m.coverKey == old {
				m.coverKey = trackKey(*t)
			}
			if m.player != nil {
				m.player.SetTitle(t.Display())
			}
		}
	case lyricsMsg:
		m.lyr[msg.key] = msg.l
	case listArtMsg:
		m.listArt[msg.url] = msg.c
	case moreMsg:
		m.addMore(msg)
	case importMsg:
		defer debug.FreeOSMemory()
		m.busy = ""
		if msg.err != nil {
			m.setStatus(errMsg(Tf("importErr", msg.err.Error())))
			break
		}
		m.lib.Playlists = append(m.lib.Playlists, msg.p)
		m.lib.Save()
		m.plCur = m.ownCount() - 1 // the new playlist (the recommendations stay below)
		m.trCur, m.trOff = 0, 0
		m.setStatus(okMsg(Tf("imported", msg.p.Name, len(msg.p.Tracks))))
	case tea.MouseMsg:
		return m.mouse(msg)
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

// ---------------- mouse ----------------

func keyFor(act string) tea.KeyMsg {
	switch act {
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(act)}
}

func (m *model) hit(x, y int) (zone, bool) {
	for i := len(m.zones) - 1; i >= 0; i-- {
		z := m.zones[i]
		if x >= z.x0 && x < z.x1 && y >= z.y0 && y < z.y1 {
			return z, true
		}
	}
	return zone{}, false
}

func (m *model) addZone(x, y, w, h int, id string, v int, act string) {
	m.zones = append(m.zones, zone{x, y, x + w, y + h, id, v, act})
}

// addNowLink: a clickable piece of Now Playing as wide as its text — "song" (the track in
// its list), "artist" (the artist's page), "playingQueue" (the queue)
func (m *model) addNowLink(x, y int, label, action string) {
	if lipgloss.Width(strings.TrimSpace(label)) > 0 {
		m.addZone(x, y, lipgloss.Width(label), 1, action, 0, "")
	}
}

// area: a part of the screen the mouse wheel acts on.
// kind: "vol" volume · "pl" playlists · "tr" tracks · "set" the settings panel
// (which also takes the clicks inside it).
type area struct {
	x0, y0, x1, y1 int // x1/y1 exclusive
	kind           string
}

func (m *model) addArea(kind string, x, y, w, h int) {
	m.areas = append(m.areas, area{x, y, x + w, y + h, kind})
}

// areaAt: the kind of the area under the pointer (the last one added wins)
// layoutRow: the row of the drawn layout under screen row y (they differ with the bar on top)
func (m *model) layoutRow(y int) int {
	if !m.barRot {
		return y
	}
	if y < 2 {
		return y + m.h - 2
	}
	return y - 2
}

func (m *model) areaAt(x, y int) string {
	for i := len(m.areas) - 1; i >= 0; i-- {
		if a := m.areas[i]; x >= a.x0 && x < a.x1 && y >= a.y0 && y < a.y1 {
			return a.kind
		}
	}
	return ""
}

func (m *model) mouse(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	if e.Action != tea.MouseActionPress { // moving with the button down / letting it go: dragging a track
		if m.drag != nil && m.anim == nil {
			e.Y = m.layoutRow(e.Y)
			return m.dragMouse(e)
		}
		return m, nil
	}
	m.drag = nil
	if m.anim != nil {
		return m, nil
	}
	e.Y = m.layoutRow(e.Y)
	if m.news {
		m.news = false
		return m, nil
	}
	if m.help {
		m.help = false
		return m, nil
	}
	if m.linkScreen {
		m.closeLink()
		return m, nil
	}
	if m.downloads.visible { // the queue window: the wheel scrolls, "Esc · Back" closes
		switch e.Button {
		case tea.MouseButtonWheelUp:
			m.downloads.offset -= 3
		case tea.MouseButtonWheelDown:
			m.downloads.offset += 3
		case tea.MouseButtonLeft:
			if z, ok := m.hit(e.X, e.Y); ok && z.id == "downloadClose" {
				m.downloads.visible = false
			}
		}
		return m, nil
	}
	kind := m.areaAt(e.X, e.Y)
	if m.settings && kind == "set" { // the settings panel handles its own area
		switch e.Button {
		case tea.MouseButtonWheelUp:
			m.settingsMouse(zone{}, false, -1)
		case tea.MouseButtonWheelDown:
			m.settingsMouse(zone{}, false, 1)
		case tea.MouseButtonLeft:
			z, ok := m.hit(e.X, e.Y)
			m.settingsMouse(z, ok, 0)
		}
		return m, nil
	}
	switch e.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		d := 1
		if e.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		switch {
		case kind == "vol": // wheel over the player = volume
			m.setVol(m.vol - d*5)
		case m.input == inAddTo:
			m.pickCur = max(0, min(len(m.lib.Playlists)-1, m.pickCur+d))
		case kind == "pl":
			m.focus = 0
			m.move(d)
		case kind == "tr":
			m.focus = 1
			m.move(d * 3)
		}
		return m, nil
	case tea.MouseButtonMiddle: // middle click on a track of your playlist: delete it (asks first)
		if z, ok := m.hit(e.X, e.Y); ok && z.id == "tr" && m.input == inNone {
			if pl := m.curList(); pl != nil && z.v < len(pl.Tracks) && pl.Tracks[z.v].Kind == "" && m.ownIndex(pl) >= 0 {
				m.focus, m.trCur = 1, z.v
				m.askDelete()
			}
		}
		return m, nil
	case tea.MouseButtonLeft, tea.MouseButtonRight:
	default:
		return m, nil
	}
	z, ok := m.hit(e.X, e.Y)
	if !ok {
		if m.input == inAddTo {
			m.input = inNone
		}
		return m, nil
	}
	right := e.Button == tea.MouseButtonRight
	dbl := !right && z.id == m.lastID && z.v == m.lastV && time.Since(m.lastClick) < 450*time.Millisecond
	m.lastID, m.lastV, m.lastClick = z.id, z.v, time.Now()
	if dbl {
		m.lastID = "" // a third click starts a new double-click
	}

	switch z.id {
	case "pl":
		if m.input == inAddTo {
			m.input = inNone
		}
		if m.plCur != z.v {
			m.trCur, m.trOff = 0, 0
		}
		m.plCur, m.focus = z.v, 0
		if dbl {
			m.focus = 1
		}
		if right {
			m.rightOnPlaylist(z.v) // twice → rename
		}
	case "tr":
		if pl := m.curList(); pl != nil && z.v < len(pl.Tracks) && pl.Tracks[z.v].Kind == "head" {
			return m, nil
		}
		m.focus, m.trCur = 1, z.v
		switch {
		case right:
			m.openPicker()
		case dbl:
			return m, m.playFrom(m.curList(), z.v)
		default: // the button may stay down: dragging the track (playlistedit.go)
			m.startDrag(z.v)
		}
	case "pick":
		m.pickChosen(z.v)
	case "pickAct":
		m.pickDo(z.act)
	case "seek":
		if m.player != nil && m.dur > 0 {
			frac := float64(e.X-z.x0) / float64(max(1, z.x1-z.x0-1))
			m.player.SeekAbs(math.Max(0, math.Min(1, frac)) * m.dur)
		}
	case "vol":
		frac := float64(e.X-z.x0+1) / float64(z.x1-z.x0)
		m.setVol(int(frac*40+0.5) * 5)
	case "cover":
		m.toggleArt()
	case "song", "playingQueue": // Now Playing (and the karaoke): the track in its list / the queue
		m.input, m.karaoke, m.settings = inNone, false, false
		m.revealPlayback(z.id == "playingQueue")
	case "artist":
		if np := m.nowPlaying(); np != nil {
			m.input, m.karaoke, m.settings = inNone, false, false
			return m, m.artistPage(*np)
		}
	case "downloadQueue":
		m.openDownloadQueue()
	case "btn":
		if m.input == inDownload && len(z.act) == 1 && z.act[0] >= '1' && z.act[0] <= '5' { // a choice of the download menu
			return m.keyInput(keyFor(z.act))
		}
		// footer/player buttons behave like their keys; an open text prompt is closed first
		if m.input != inNone && m.input != inConfirm && z.act != "tab" && !strings.HasPrefix(z.act, "src:") {
			m.input = inNone
		}
		if strings.HasPrefix(z.act, "src:") {
			m.setSource(strings.TrimPrefix(z.act, "src:"))
			return m, nil
		}
		if _, isAction := bindings[z.act]; isAction && m.input == inNone {
			m.capture, m.setEdit = "", false
			return m.doAction(z.act)
		}
		return m.key(keyFor(z.act))
	}
	return m, nil
}

// ---------------- keyboard ----------------

func (m *model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if s == "ctrl+c" {
		return m, tea.Quit
	}
	if m.anim != nil { // any key skips an animation (the exit one quits at once)
		closing := m.anim.closing
		m.anim = nil
		if closing {
			return m, tea.Quit
		}
		return m, nil
	}
	if m.linkScreen { // the QR code: O opens it big in its own window, any other key closes it
		if normKey(s) == "o" || normKey(s) == "O" {
			m.showLinkQR()
			return m, nil
		}
		if time.Since(m.linkOpened) > 600*time.Millisecond {
			m.closeLink()
		}
		return m, nil
	}
	if m.news {
		m.news = false
		return m, nil
	}
	if m.downloads.visible { // the queue window
		switch s {
		case "esc", "backspace":
			m.downloads.visible = false
		case "up":
			m.downloads.offset--
		case "down":
			m.downloads.offset++
		case "pgup":
			m.downloads.offset -= m.h - 3
		case "pgdown":
			m.downloads.offset += m.h - 3
		}
		return m, nil
	}
	if m.input != inNone {
		return m.keyInput(k)
	}
	if m.settings {
		return m.settingsKey(k)
	}
	if m.layEdit {
		if curStyle(m.cfg).id != "custom" {
			m.layEdit = false
		} else {
			return m.layoutKey(k)
		}
	}
	if m.help {
		m.help = false
		return m, nil
	}
	if m.karaoke && (s == "up" || s == "down") { // karaoke: ↑ / ↓ = size of the lyrics
		if s == "up" {
			m.stepLyrSize(1)
		} else {
			m.stepLyrSize(-1)
		}
		return m, nil
	}
	pl := m.curList()
	// fixed navigation keys
	switch s {
	case "up":
		m.move(-1)
		return m, nil
	case "down":
		m.move(1)
		return m, nil
	case "pgup":
		m.move(-10)
		return m, nil
	case "pgdown":
		m.move(10)
		return m, nil
	case "home":
		m.move(-1 << 20)
		return m, nil
	case "end":
		m.move(1 << 20)
		return m, nil
	case "enter":
		if m.focus == 0 {
			m.focus, m.trCur, m.trOff = 1, 0, 0
			m.move(0)
		} else if pl != nil {
			return m, m.playFrom(pl, m.trCur)
		}
		return m, nil
	case "esc", "backspace": // back to the previously opened list (artist → album → …)
		if s == "esc" && m.karaoke {
			m.karaoke = false
			return m, nil
		}
		if keymap[s] == "" && m.goBack() {
			return m, nil
		}
	}
	n := normKey(s) // Cyrillic layout → same physical key
	if act := keymap[n]; act != "" {
		return m.doAction(act)
	}
	// vim-style navigation for keys that aren't bound to an action
	switch n {
	case "k":
		m.move(-1)
	case "j":
		m.move(1)
	case "g":
		m.move(-1 << 20)
	case "G":
		m.move(1 << 20)
	}
	return m, nil
}

// doAction runs a rebindable action (keyboard, player buttons and footer buttons)
func (m *model) doAction(act string) (tea.Model, tea.Cmd) {
	pl := m.curList()
	switch act {
	case "quit":
		return m, m.quit()
	case "help":
		m.help, m.settings = true, false
	case "settings":
		m.openSettings()
	case "focus":
		m.focus ^= 1
	case "play":
		if m.player != nil && m.playing {
			m.player.TogglePause()
		} else if pl != nil && len(pl.Tracks) > 0 {
			return m, m.playFrom(pl, m.trCur)
		}
	case "next":
		m.waveSkipped()
		return m, m.next(false)
	case "prev":
		return m, m.prev()
	case "seekFwd":
		if m.player != nil {
			m.player.Seek(5)
		}
	case "seekBack":
		if m.player != nil {
			m.player.Seek(-5)
		}
	case "volUp":
		m.setVol(m.vol + 5)
	case "volDown":
		m.setVol(m.vol - 5)
	case "shuffle":
		m.shuffle = !m.shuffle
	case "shufflePl": // the order of the playlist itself, not the shuffle mode
		m.askShuffle()
	case "repeat":
		m.repeat = (m.repeat + 1) % 4
		m.cfg.Repeat = m.repeat
		m.cfg.Save()
		m.setStatus(okMsg(T([]string{"rep0", "rep1", "rep2", "rep3"}[m.repeat])))
		if m.repeat != 3 && m.wv.on && m.wv.chained { // that wave came from this mode
			m.wv.on = false
		}
		m.chainWave()
		return m, tea.Batch(m.prefetchNext(), m.waveRefill())
	case "art":
		m.toggleArt()
	case "artist":
		return m, m.artistOfTrack()
	case "karaoke":
		m.toggleKaraoke()
	case "theme":
		applyTheme(nextTheme())
		m.cfg.Theme = th.Name
		m.cfg.Save()
		m.setStatus(okMsg(Tf("theme", th.Name)))
	case "search":
		m.input, m.buf = inSearch, ""
	case "import":
		m.input, m.buf = inImport, ""
	case "newPl":
		m.input, m.buf = inNewPl, ""
	case "like":
		if m.likePressed() { // ♥ twice on an opened album / playlist → saved to your playlists
			break
		}
		// in the wave ♥ means "the playing track" and steers the wave towards it
		if np := m.nowPlaying(); np != nil && (m.wv.on || m.selTrack() == nil) {
			m.addTo(m.lib.Playlists[0], *np)
			m.waveLiked(*np)
		} else if t := m.selTrack(); t != nil {
			m.addTo(m.lib.Playlists[0], *t)
		}
	case "wave":
		return m, m.toggleWave()
	case "lang":
		lang = (lang + 1) % len(langCodes)
		m.cfg.Lang = langCodes[lang]
		m.cfg.Save()
		m.setStatus(okMsg(T("langSet")))
	case "add":
		if m.selTrack() != nil {
			m.openPicker()
		}
	case "delete":
		m.askDelete()
	case "phone":
		m.toPhone()
	case "download":
		m.input = inDownload
	case "downloadTrack":
		return m, m.downloadSelection(false)
	case "sendDownloads":
		m.sendDownloads()
	}
	return m, nil
}

func (m *model) setVol(v int) {
	m.vol = max(0, min(200, v))
	if m.player != nil {
		m.player.SetVolume(m.vol)
	}
	m.cfg.Volume = m.vol
}

func (m *model) selTrack() *Track {
	pl := m.curList()
	if pl == nil || m.focus != 1 || m.trCur >= len(pl.Tracks) {
		return nil
	}
	return &pl.Tracks[m.trCur]
}

func trackKey(t Track) string {
	k := t.URL + "|" + t.Query + "|" + t.Title
	if t.Start > 0 { // tracks of one CUE image share its file
		k += "|" + strconv.FormatFloat(t.Start, 'f', 2, 64)
	}
	return k
}

func (m *model) addTo(p *Playlist, t Track) {
	if t.Kind != "" {
		return
	}
	for _, x := range p.Tracks {
		if trackKey(x) == trackKey(t) {
			m.setStatus("· " + Tf("alreadyIn", p.Name))
			return
		}
	}
	p.Tracks = append(p.Tracks, t)
	m.lib.Save()
	m.setStatus(okMsg(Tf("addedTo", p.Name)))
}

func (m *model) askDelete() {
	pl := m.curList()
	if pl == nil || m.isSearch(pl) {
		return
	}
	if m.isRec(pl) {
		m.setStatus("· " + T("rec.readOnly"))
		return
	}
	if m.focus == 1 {
		if m.trCur >= len(pl.Tracks) {
			return
		}
		i := m.trCur
		name := pl.Tracks[i].Display()
		m.input, m.buf = inConfirm, Tf("delTrack", sanitize(name))
		m.confirm = func() {
			pl.Tracks = append(pl.Tracks[:i], pl.Tracks[i+1:]...)
			m.lib.Save()
			m.move(0)
		}
		return
	}
	idx := m.plCur
	if m.search != nil {
		idx--
	}
	if idx == 0 {
		m.setStatus("· " + T("cantDelLiked"))
		return
	}
	m.input, m.buf = inConfirm, Tf("delPl", sanitize(pl.Name))
	m.confirm = func() {
		m.lib.Playlists = append(m.lib.Playlists[:idx], m.lib.Playlists[idx+1:]...)
		m.lib.Save()
		m.plCur--
	}
}

func (m *model) move(d int) {
	if m.focus == 0 {
		n := len(m.lists())
		old := m.plCur
		m.plCur = max(0, min(n-1, m.plCur+d))
		if m.plCur != old {
			m.trCur, m.trOff = 0, 0
		}
		return
	}
	pl := m.curList()
	if pl == nil {
		return
	}
	n := len(pl.Tracks)
	m.trCur = max(0, min(n-1, m.trCur+d))
	// section titles of an artist page are not selectable: step over them
	step := 1
	if d < 0 {
		step = -1
	}
	for try := 0; try < 2 && n > 0; try++ {
		i := m.trCur
		for i >= 0 && i < n && pl.Tracks[i].Kind == "head" {
			i += step
		}
		if i >= 0 && i < n {
			m.trCur = i
			return
		}
		step = -step
	}
}

func (m *model) keyInput(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	switch m.input {
	case inDownload:
		m.input = inNone
		switch s {
		case "1":
			return m, m.downloadSelection(false)
		case "2":
			return m, m.downloadSelection(true)
		case "3":
			return m, openDownloads()
		case "4":
			m.showDownloads()
		case "5":
			m.openDownloadQueue()
		}
		return m, nil
	case inConfirm:
		if s == "y" || s == "н" || s == "enter" {
			m.confirm()
		}
		m.input = inNone
		return m, nil
	case inAddTo:
		switch s {
		case "up", "k":
			m.pickCur = max(0, m.pickCur-1)
		case "down", "j":
			m.pickCur = min(len(m.lib.Playlists)-1, m.pickCur+1)
		case "enter":
			m.pickChosen(m.pickCur)
		case "esc", "q":
			m.input = inNone
		default:
			// the picker's buttons by key: m — move instead of copy, d / Del — delete
			for _, a := range m.pickActs() {
				if map[string]string{"m": "move", "ь": "move", "d": "del", "в": "del", "delete": "del"}[s] == a.id {
					m.pickDo(a.id)
					break
				}
			}
		}
		return m, nil
	}
	switch k.Type {
	case tea.KeyEsc:
		m.input = inNone
	case tea.KeyBackspace:
		if r := []rune(m.buf); len(r) > 0 {
			m.buf = string(r[:len(r)-1])
		}
		m.liveLib()
	case tea.KeyCtrlU:
		m.buf = ""
	case tea.KeyTab:
		if m.input == inSearch {
			m.setSource(nextSource(m.searchSrc, 1))
		}
	case tea.KeyEnter:
		q := strings.TrimSpace(m.buf)
		kind := m.input
		m.input = inNone
		if q == "" && kind == inSearch && m.searchSrc == "sub" { // an empty SUB search: the server's library
			m.busy = T("subLoading")
			return m, func() tea.Msg {
				p, err := subsonicHome()
				return openMsg{list: p, err: err}
			}
		}
		if q == "" {
			return m, nil
		}
		switch kind {
		case inSearch:
			src, cfg := m.searchSrc, m.cfg
			if src == "lib" { // already filtered live while typing
				m.focus = 1
				return m, nil
			}
			if p, ok := pathExists(q); ok { // a file or a folder of this computer
				return m, func() tea.Msg { return openFilesMsg{p: localPlaylist([]string{p})} }
			}
			if looksLikePath(q) { // a path that isn't there: say so instead of searching the web for it
				return m, func() tea.Msg { return openFilesMsg{missing: []string{q}} }
			}
			if m.cfg.SearchSrc != src { // the source you actually searched with becomes the default
				m.cfg.SearchSrc = src
				m.cfg.Save()
			}
			m.busy = Tf("searching", sanitize(q))
			return m, func() tea.Msg { return runSearch(cfg, src, q) }
		case inImport:
			cfg := m.cfg
			m.busy = T("importing")
			return m, func() tea.Msg {
				p, err := Import(cfg, q, func(s string) { prog.Send(statusMsg(s)) })
				return importMsg{p, err}
			}
		case inNewPl:
			m.lib.Playlists = append(m.lib.Playlists, &Playlist{Name: q})
			m.lib.Save()
			m.plCur, m.focus = m.ownCount()-1, 0
			m.setStatus(okMsg(Tf("created", q)))
		case inRename:
			m.finishRename(q)
		}
	case tea.KeyRunes, tea.KeySpace:
		m.buf += string(k.Runes)
		m.liveLib()
	}
	return m, nil
}

// ---------------- view ----------------

func (m *model) View() string {
	m.zones = m.zones[:0]
	m.areas = m.areas[:0]
	// the classic console wraps a line that touches the last column → keep one spare
	W := m.w
	if legacyConsole {
		W--
	}
	if W < 60 || m.h < 16 {
		return stB.Render(AppName) + stDim.Render(T("tooSmall"))
	}
	st := curStyle(m.cfg)
	stillOn = st.still
	var out string
	if m.news && m.anim == nil {
		return m.viewNews(W, m.h)
	}
	if m.downloads.visible && m.anim == nil {
		return m.viewDownloadQueue(W)
	}
	if m.linkScreen && m.anim == nil {
		return m.viewLink(W, m.h)
	}
	if st.view != nil {
		m.leftW, m.plW = 0, 0
		out = st.view(m, W, m.h)
	} else {
		out = m.viewLegacy(W)
	}

	// hard guarantee: never wider or taller than the window, so nothing scrolls away
	lines := strings.Split(out, "\n")
	if len(lines) > m.h {
		lines = lines[:m.h]
	}
	for i, l := range lines {
		if lipgloss.Width(l) > W {
			lines[i] = trunc2(l, W)
		}
	}
	// --bar-top: the two bottom rows (the status / prompt line and the key hints) go to the
	// top. Every style (Zen too: its quiet status line and hints are its last two rows on
	// every page) keeps them at the very bottom, so the screen is turned as a whole and the
	// click zones stay where they were drawn (mouse() turns the pointer back).
	m.barRot = barTop && len(lines) == m.h && m.h > 2
	if m.barRot {
		lines = append(lines[m.h-2:], lines[:m.h-2]...)
	}
	if m.anim != nil {
		if st.anim != nil {
			return st.anim(m, strings.Join(lines, "\n"), W)
		}
		return m.viewAnim(strings.Join(lines, "\n"), W)
	}
	return strings.Join(lines, "\n")
}

// viewLegacy: the original interface (style "legacy") — the player on the left,
// playlists in the middle, tracks on the right
func (m *model) viewLegacy(W int) string {
	bodyH := m.h - 3
	m.leftW = min(56, max(34, W*2/5))
	rightW := W - m.leftW

	var body string
	switch {
	case m.karaoke && !m.settings && !m.help:
		body = m.viewKaraoke(W, bodyH)
		m.leftW, m.plW = W, 0 // the wheel anywhere = volume
		m.addArea("vol", 0, 0, W, m.h)
	case m.settings:
		m.plW = rightW
		m.addArea("vol", 0, 0, m.leftW, m.h)
		m.addArea("set", m.leftW, 0, rightW, m.h-2)
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.viewNow(m.leftW, bodyH), m.viewSettings(m.leftW, rightW, bodyH))
	case m.help:
		m.plW = rightW
		m.addArea("vol", 0, 0, m.leftW, m.h)
		m.addArea("pl", m.leftW, 0, rightW, m.h)
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.viewNow(m.leftW, bodyH), box("HELP", m.helpLines(rightW-2), rightW, bodyH, true))
	default:
		m.plW = min(32, max(20, rightW/3))
		m.addArea("vol", 0, 0, m.leftW, m.h)
		m.addArea("pl", m.leftW, 0, m.plW, m.h)
		m.addArea("tr", m.leftW+m.plW, 0, rightW-m.plW, m.h)
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.viewNow(m.leftW, bodyH),
			m.viewPlaylists(m.leftW, m.plW, bodyH), m.viewTracks(m.leftW+m.plW, rightW-m.plW, bodyH))
	}
	return m.viewHeader(W) + "\n" + body + "\n" + m.viewFooter(W)
}

func grad(s string, a, b [3]float64) string {
	rs := []rune(s)
	var sb strings.Builder
	for i, r := range rs {
		t := 0.0
		if len(rs) > 1 {
			t = float64(i) / float64(len(rs)-1)
		}
		fmt.Fprintf(&sb, "\x1b[1;38;2;%d;%d;%dm%c", int(a[0]+(b[0]-a[0])*t), int(a[1]+(b[1]-a[1])*t), int(a[2]+(b[2]-a[2])*t), r)
	}
	return sb.String() + "\x1b[0m"
}

func (m *model) viewHeader(W int) string {
	l := grad(" "+G.Logo, th.A, th.B) + stDim.Render("  ::  digital audio terminal  ::  "+th.Name)
	dot := stPlay.Render(G.Dot)
	if !m.playing {
		dot = stDim.Render(G.Dot)
	}
	r := dot + stText.Render(" "+time.Now().Format("15:04")+" ")
	fill := W - lipgloss.Width(l) - lipgloss.Width(r) - 6
	if fill < 2 {
		return l
	}
	return l + " " + stDeep(strings.Repeat("·", fill)) + " " + grad("░▒▓", th.C, th.B) + " " + r
}

// lineB builds a line while tracking its visible width (for click zones)
type lineB struct {
	sb strings.Builder
	x  int
}

func (b *lineB) add(s string) int {
	x := b.x
	b.sb.WriteString(s)
	b.x += lipgloss.Width(s)
	return x
}

func (m *model) viewNow(w, h int) string {
	return box("NOW PLAYING", m.panelNow(1, 2, w-2, h-2), w, h, false)
}

// panelNow: the content of the legacy "now playing" column (cover, title, progress,
// state, buttons, volume, visualizer) for an area iw cells wide and ph rows high
// whose first cell is at screen (px, by). Click zones are registered there.
func (m *model) panelNow(px, by, iw, ph int) []string {
	bx, h := px-1, ph+2 // row i of the content → screen y = by+i
	free := 12          // lines under the cover
	if m.liveEQ() {
		free++ // the equalizer is two rows high
	}
	ch := max(4, min((iw-2)/2, h-free))
	if p := m.nowOpt.coverPct; p > 0 && p < 100 { // the style constructor: a smaller cover
		ch = max(3, ch*p/100)
	}
	cw := ch * 2
	lines := []string{""}
	coverZone, coverRows := -1, 0
	if !m.nowOpt.coverOff {
		art := m.cover.Render(m.angle, cw, ch, m.artMode)
		padL := max(0, (iw-cw)/2)
		for _, ln := range strings.Split(art, "\n") {
			lines = append(lines, strings.Repeat(" ", padL)+ln)
		}
		coverZone, coverRows = len(m.zones), len(lines)
		m.addZone(bx+1+padL, by+1, cw, ch, "cover", 0, "")
	}
	firstZone := len(m.zones)

	t := m.nowPlaying()
	title, artist, src := T("silence"), T("hintSearch"), ""
	if t != nil {
		title, artist, src = t.Title, t.Artist, srcTag(t.Source)
	}
	title, artist = trunc(title, iw-2), trunc(artist, iw-6)
	lines = append(lines, "", " "+stBold.Inherit(stA).Render(title))
	if t != nil { // the title → the track in its list, the artist → the artist's page
		m.addNowLink(bx+2, by+len(lines)-1, title, "song")
		m.addNowLink(bx+2, by+len(lines), artist, "artist")
		m.addNowLink(bx+3+lipgloss.Width(artist), by+len(lines), src, "song")
	}
	lines = append(lines, " "+stB.Render(artist)+" "+src)

	// progress (click to seek)
	tpos := fmtDur(m.pos)
	pw := max(5, iw-6-runewidth.StringWidth(tpos)-runewidth.StringWidth(fmtDur(m.dur)))
	frac := 0.0
	if m.dur > 0 {
		frac = math.Min(1, m.pos/m.dur)
	}
	fill := int(frac * float64(pw))
	var pb lineB
	pb.add(" " + stText.Render(tpos) + " ")
	bx0 := pb.add(grad(strings.Repeat(G.Fill, fill), th.C, th.A) + stB.Render(G.Knob) + stDeep(strings.Repeat(G.Empty, max(0, pw-fill))))
	pb.add(" " + stDim.Render(fmtDur(m.dur)))
	m.addZone(bx+1+bx0, by+len(lines), pw+1, 1, "seek", 0, "")
	lines = append(lines, pb.sb.String())

	// state + eq
	state := stPlay.Render(G.Play + " PLAY")
	switch {
	case !m.playing:
		state = stDim.Render(G.Stop + " STOP")
	case m.buffering:
		state = stA.Render(spinner() + " LOAD")
	case m.paused:
		state = stB.Render(G.Pause + " PAUSE")
	}
	orbAt := -1 // Pulsar: first of the rows it shares with the state, buttons and volume
	if eqMode(m.cfg) == eqOrb && iw >= orbMinIW {
		orbAt = len(lines)
		lines = append(lines, "", " "+state)
	} else {
		eqTop, eqBot := m.viewEQ(iw - 12)
		if eqTop != "" {
			lines = append(lines, " "+pad("", 10)+eqTop)
		}
		lines = append(lines, " "+pad(state, 10)+eqBot)
	}

	// transport buttons (clickable)
	var cb *lineB
	var y int
	btn := func(label, act string, on bool) {
		st := stBtn
		if on {
			st = stBtnOn
		}
		s := st.Render(" " + label + " ")
		x := cb.add(s)
		m.addZone(bx+1+x, y, lipgloss.Width(s), 1, "btn", 0, act)
		cb.add(" ")
	}
	pp := G.Play
	if m.playing && !m.paused {
		pp = G.Pause
	}
	liked := false
	if np := m.nowPlaying(); np != nil {
		for _, t := range m.lib.Playlists[0].Tracks {
			if trackKey(t) == trackKey(*np) {
				liked = true
				break
			}
		}
	}
	cb, y = &lineB{}, by+len(lines)
	cb.add(" ")
	btn(G.Prev, "prev", false)
	btn(pp, "play", m.playing && !m.paused)
	btn(G.Next, "next", false)
	btn("♥", "like", liked)
	lines = append(lines, cb.sb.String())

	cb, y = &lineB{}, by+len(lines)
	cb.add(" ")
	btn(G.Wave+" WAVE", "wave", m.wv.on)
	btn(G.Shuf+" SHUF", "shuffle", m.shuffle)
	btn([]string{G.Rep + " OFF", G.Rep + " ALL", G.Rep + " ONE", G.Wave + " SIM"}[m.repeat], "repeat", m.repeat > 0)
	lines = append(lines, cb.sb.String())

	// volume (click / wheel)
	var vbld lineB
	vbld.add(" " + stDim.Render("VOL "))
	vb := (m.vol*10 + 100) / 200
	vx := vbld.add(grad(strings.Repeat(G.VolOn, vb), th.C, th.A) + stDeep(strings.Repeat(G.VolOff, 10-vb)))
	vbld.add(stText.Render(fmt.Sprintf(" %3d", m.vol)))
	m.addZone(bx+1+vx, by+len(lines), 10, 1, "vol", 0, "")
	lines = append(lines, vbld.sb.String())
	switch {
	case m.wv.on:
		info := fmt.Sprintf("%s WAVE · +%d", G.Wave, len(m.queue)-m.qIdx-1)
		if m.wv.loading {
			info += " " + spinner()
		}
		info = trunc(info, iw-2)
		m.addNowLink(bx+2, by+len(lines), info, "playingQueue")
		lines = append(lines, " "+stA.Render(info))
	case m.qName != "": // the playlist playing: a click shows the queue
		info := trunc(fmt.Sprintf("%s %s  %d/%d", G.Note, m.qName, m.qIdx+1, len(m.queue)), iw-2)
		m.addNowLink(bx+2, by+len(lines), info, "playingQueue")
		lines = append(lines, " "+stDim.Render(info))
	case orbAt >= 0:
		lines = append(lines, "") // the Pulsar uses this row too
	}
	if orbAt >= 0 {
		m.placeOrb(lines[orbAt:], iw)
	}
	if m.nowOpt.coverLow && coverZone >= 0 { // the style constructor: the cover under the buttons
		rest, gap := len(lines)-coverRows, 0
		if len(lines) < ph { // an empty row between the buttons and the cover when it fits
			gap = 1
		}
		for i := firstZone; i < len(m.zones); i++ {
			m.zones[i].y0 -= coverRows - 1
			m.zones[i].y1 -= coverRows - 1
		}
		m.zones[coverZone].y0 += rest + gap
		m.zones[coverZone].y1 += rest + gap
		low := append([]string{""}, lines[coverRows:]...)
		if gap == 1 {
			low = append(low, "")
		}
		lines = append(low, lines[1:coverRows]...)
	}
	return lines
}

func lerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func spinner() string {
	if stillOn {
		return "…"
	}
	return G.Spin[(time.Now().UnixMilli()/150)%int64(len(G.Spin))]
}

func srcTag(s string) string {
	switch s {
	case "yt":
		return lipgloss.NewStyle().Foreground(colRed).Render("YT")
	case "sc":
		return lipgloss.NewStyle().Foreground(colOrange).Render("SC")
	case "sp":
		return lipgloss.NewStyle().Foreground(colGreen).Render("SP")
	case "sub":
		return stB.Render("SB")
	}
	return "  "
}

func (m *model) viewPlaylists(bx, w, h int) string {
	return box("PLAYLISTS", m.panelPlaylists(bx+1, 2, w-2, h-2), w, h, m.focus == 0)
}

// panelPlaylists: the rows of the playlist list for an area iw × rows cells
// whose first cell is at screen (x, y). Scrolls by itself, registers the click zones.
func (m *model) panelPlaylists(x, y, iw, rows int) []string {
	ls := m.lists()
	var lines []string
	for _, i := range m.plLayout(rows) {
		if i < 0 { // between your playlists and the recommendations
			lines = append(lines, "")
			continue
		}
		p := ls[i]
		icon := G.Arrow + " "
		if m.isSearch(p) {
			icon = G.Search + " "
		} else if m.isRec(p) {
			icon = ""
		}
		cnt := strconv.Itoa(len(p.Tracks))
		txt := pad(icon+trunc(p.Name, iw-len(cnt)-4), iw-len(cnt)-1) + cnt + " "
		m.addZone(x, y+len(lines), iw, 1, "pl", i, "")
		switch {
		case m.drag != nil && m.drag.over == i: // a dragged track would land here
			lines = append(lines, stKey.Render(txt))
		case i == m.plCur && m.focus == 0:
			lines = append(lines, stSel.Render(txt))
		case i == m.plCur:
			lines = append(lines, stSelDim.Render(txt))
		case m.isSearch(p):
			lines = append(lines, stA.Render(txt))
		case m.isRec(p):
			lines = append(lines, stB.Render(txt))
		default:
			lines = append(lines, stText.Render(txt))
		}
	}
	return lines
}

func (m *model) viewTracks(bx, w, h int) string {
	title, lines := m.panelTracks(bx+1, 2, w-2, h-2)
	if pl := m.curList(); pl != nil && m.input != inAddTo {
		if d := listDur(pl.Tracks); d != "" && lipgloss.Width(title)+len(d)+8 < w {
			title += " · " + d
		}
	}
	return box(title, lines, w, h, m.focus == 1 || m.input == inAddTo)
}

// panelTracks: the track list of the selected playlist (or the "add to playlist"
// picker, or the hint of an empty list) for an area iw × ph cells whose first
// cell is at screen (x, y); title is the caption of the panel. An opened artist /
// album / playlist gets its picture header on top. Scrolls by itself, registers
// the click zones.
func (m *model) panelTracks(x, y, iw, ph int) (title string, lines []string) {
	h := ph + 2
	pl := m.curList()
	if m.input == inAddTo {
		lines := []string{stDim.Render(T("addToHint"))}
		if acts := m.pickActLine(x+1, y+1); acts != "" { // delete / move instead of copy
			lines = append(lines, " "+acts)
		}
		lines = append(lines, "")
		for i, p := range m.lib.Playlists {
			t := pad(" "+G.Arrow+" "+trunc(p.Name, iw-4), iw)
			m.addZone(x, y+len(lines), iw, 1, "pick", i, "")
			if i == m.pickCur {
				lines = append(lines, stSel.Render(t))
			} else {
				lines = append(lines, stText.Render(t))
			}
		}
		return "ADD TO", lines
	}
	if pl == nil {
		return "TRACKS", nil
	}
	title = strings.ToUpper(pl.Name)
	head := m.viewListHead(pl, iw, h)
	rows := h - 2 - len(head)
	if len(pl.Tracks) == 0 {
		return title, []string{"", stDim.Render(T("empty1")), stDim.Render(T("empty2")), stDim.Render(T("empty3"))}
	}
	m.trOff = scroll(m.trCur, m.trOff, rows)
	np := m.nowPlaying()
	lines = head
	heads := 0 // section titles above: rows are numbered without them
	for _, t := range pl.Tracks[:min(m.trOff, len(pl.Tracks))] {
		if t.Kind == "head" {
			heads++
		}
	}
	for i := m.trOff; i < len(pl.Tracks) && len(lines)-len(head) < rows; i++ {
		t := pl.Tracks[i]
		if t.Kind == "head" { // section title of an artist page
			heads++
			h := " " + G.Dia + " " + strings.ToUpper(t.Title) + " "
			lines = append(lines, stA.Bold(true).Render(h)+stDeep(strings.Repeat(G.H, max(0, iw-lipgloss.Width(h)))))
			continue
		}
		playing := np != nil && trackKey(*np) == trackKey(t) && m.qName == pl.Name
		mark := "  "
		if playing {
			mark = G.Note + " "
		}
		num := fmt.Sprintf("%02d ", i+1-heads)
		dur := ""
		if t.Duration > 0 {
			dur = fmtDurShort(t.Duration)
		}
		nameW := iw - 2 - len(num) - 3 - 7
		name := t.Title
		switch {
		case t.Kind == "artist":
			name += " · " + T("kindArtist")
		case t.Kind == "album" && t.Info != "" && strings.HasSuffix(pl.Name, " · "+T("kindArtist")):
			name += " · " + t.Info // on the artist page the artist is obvious
		case t.Kind == "album" && t.Artist != "":
			name += " · " + T("kindAlbum") + " · " + t.Artist
			if t.Info != "" {
				name += " · " + t.Info
			}
		case t.Kind == "playlist" && t.Artist != "":
			name += " · " + T("kindPlaylist") + " · " + t.Artist
		case t.Kind == "playlist":
			name += " · " + T("kindPlaylist")
		case t.Artist != "":
			name += " · " + t.Artist
		}
		if name == "" {
			name = t.URL
		}
		body := pad(trunc(name, nameW), nameW)
		durS := fmt.Sprintf("%7s", dur)
		m.addZone(x, y+len(lines), iw, 1, "tr", i, "")
		sel := i == m.trCur
		switch {
		case sel && m.focus == 1:
			lines = append(lines, stSel.Render(mark+num+body)+" "+kindTag(t)+stSel.Render(durS))
		case sel:
			lines = append(lines, stSelDim.Render(mark+num+body)+" "+kindTag(t)+stSelDim.Render(durS))
		case playing:
			lines = append(lines, stPlay.Render(mark+num+body)+" "+kindTag(t)+stPlay.Render(durS))
		default:
			lines = append(lines, stDim.Render(mark+num)+stText.Render(body)+" "+kindTag(t)+stDim.Render(durS))
		}
	}
	return title, lines
}

func (m *model) viewFooter(W int) string {
	l1, l2 := m.footerLines(0, m.h-2, m.h-1, W)
	return l1 + "\n" + l2
}

// footerLines: the two service lines, W cells wide, drawn from screen column x.
// l1 (screen row y1) is the text prompt (search / import / new playlist / rename /
// confirm) or the status; l2 (screen row y2) is the row of clickable key hints.
func (m *model) footerLines(x, y1, y2, W int) (l1, l2 string) {
	cur := stB.Render("█")
	if !stillOn && time.Now().UnixMilli()/500%2 == 0 {
		cur = " "
	}
	var b lineB
	chip := func(label, act string, on bool) {
		st := stBtn
		if on {
			st = stKey
		}
		s := st.Render(" " + label + " ")
		bx := b.add(s)
		m.addZone(x+bx, y1, lipgloss.Width(s), 1, "btn", 0, act)
	}
	switch m.input {
	case inSearch:
		b.add(stA.Render(" " + G.Search + " " + T("fSearch") + " "))
		for _, id := range searchSources {
			chip(srcLabel[id], "src:"+id, m.searchSrc == id)
		}
		b.add(" " + stText.Render(sanitize(m.buf)) + cur + stDim.Render(searchHint(m.searchSrc, m.buf)))
	case inImport:
		b.add(stA.Render(" "+T("fImport")+" ") + stText.Render(sanitize(m.buf)) + cur + stDim.Render(T("fImportHint")))
	case inNewPl:
		b.add(stA.Render(" "+T("fNewPl")+" ") + stText.Render(sanitize(m.buf)) + cur)
	case inRename:
		b.add(stA.Render(" "+T("fRename")+" ") + stText.Render(sanitize(m.buf)) + cur + stDim.Render(T("fRenameHint")))
	case inDownload:
		b.add(stA.Render(" " + T("a.download") + " "))
		chip("1 "+T("dl.track"), "1", true)
		b.add(" ")
		chip("2 "+T("dl.playlist"), "2", false)
		b.add(" ")
		chip("3 "+T("dl.folder"), "3", false)
		b.add(" ")
		chip("4 "+T("dl.open"), "4", false)
		b.add(" ")
		chip("5 "+T("dl.queueButton"), "5", false)
	case inConfirm:
		b.add(stB.Render(" " + G.Err + " " + m.buf + "  "))
		chip(T("yes"), "y", true)
		b.add(" ")
		chip(T("no"), "esc", false)
	default:
		switch {
		case m.downloads.working(): // the downloads; a click opens the queue
			prefix := " " + spinner() + " "
			progress := prefix + m.downloads.summary(W-lipgloss.Width(prefix))
			b.add(stA.Render(progress))
			m.addZone(x, y1, min(W, lipgloss.Width(progress)), 1, "downloadQueue", 0, "")
		case m.busy != "":
			b.add(stA.Render(" " + spinner() + " " + m.busy))
		case m.status != "" && time.Since(m.statusAt) < 6*time.Second:
			b.add(stPlay.Render(" " + m.status))
		default:
			b.add(stDeep(" ░▒▓ ready ▓▒░"))
		}
	}
	l1 = trunc2(b.sb.String(), W)

	// footer buttons show the CURRENT key of each action (they can be rebound in Z)
	keys := [][2]string{{"play", "play"}, {"wave", "wave"}, {"search", "search"}, {"download", T("dl.button")}, {"sendDownloads", T("dl.phone")}, {"import", "import"}, {"newPl", "new"},
		{"like", "♥"}, {"add", "add"}, {"theme", "theme"}, {"settings", "settings"}, {"help", "help"}, {"quit", "quit"}}
	var k lineB
	for _, kk := range keys {
		part := stKey.Render(" "+keyShort(kk[0])+" ") + stDim.Render(" "+kk[1]+"  ")
		if k.x+lipgloss.Width(part) > W {
			break
		}
		kx := k.add(part)
		m.addZone(x+kx, y2, lipgloss.Width(part)-1, 1, "btn", 0, kk[0])
	}
	return l1, k.sb.String()
}

func (m *model) helpLines(w int) []string {
	out := []string{""}
	for i, l := range []string{T("h.mouse1"), T("h.mouse2"), T("h.mouse3"), T("h.mouse4"), T("h.mouse5"), T("h.mouse6"), T("h.mouse7")} {
		head := ""
		if i == 0 {
			head = T("h.mouse")
		}
		out = append(out, "  "+stA.Render(pad(head, 10))+stText.Render(l))
	}
	out = append(out, "  "+stA.Render(pad("↑↓ Enter", 10))+stText.Render(T("h.nav")+" · "+T("h.enter")),
		"  "+stA.Render(pad("Esc", 10))+stText.Render(T("h.back")),
		"  "+stA.Render(pad(keyShort("like")+" "+keyShort("like"), 10))+stText.Render(T("h.saveList")), "")
	// every rebindable action with its current key, in two columns
	colW := max(24, (w-4)/2)
	for i := 0; i < len(actions); i += 2 {
		line := ""
		for j := i; j < min(i+2, len(actions)); j++ {
			a := actions[j].id
			cell := stA.Render(pad(keyLabel(bindings[a]), 7)) + stText.Render(trunc(T("a."+a), colW-9))
			line += "  " + pad(cell, colW-2)
		}
		out = append(out, line)
	}
	out = append(out, "", stDim.Render(T("h.rebind")), stDim.Render(T("h.keys")), stDim.Render(T("h.close")))
	return out
}

// ---------------- drawing helpers ----------------

func box(title string, lines []string, w, h int, focused bool) string {
	bc := lipgloss.NewStyle().Foreground(hexc(lerp3(th.C, [3]float64{20, 22, 30}, 0.45)))
	tc := stDim
	if focused {
		bc = lipgloss.NewStyle().Foreground(hexc(th.B))
		tc = stA.Bold(true)
	}
	iw := w - 2
	t := " " + G.Dia + " " + trunc(title, iw-10) + " " + G.Dia + " "
	tw := lipgloss.Width(t)
	var sb strings.Builder
	sb.WriteString(bc.Render(G.TL+G.H) + tc.Render(t) + bc.Render(strings.Repeat(G.H, max(0, iw-1-tw))+G.TR) + "\n")
	side := bc.Render(G.V)
	for i := 0; i < h-2; i++ {
		ln := ""
		if i < len(lines) {
			ln = lines[i]
		}
		sb.WriteString(side + pad(ln, iw) + side + "\n")
	}
	sb.WriteString(bc.Render(G.BL + strings.Repeat(G.H, iw) + G.BR))
	return sb.String()
}

// pad an ANSI string to visible width w (truncating if longer)
func pad(s string, w int) string {
	vw := lipgloss.Width(s)
	if vw > w {
		return trunc2(s, w)
	}
	return s + strings.Repeat(" ", w-vw)
}

// trunc sanitizes plain text and cuts it to w cells
func trunc(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return runewidth.Truncate(sanitize(s), w, "…")
}

// ANSI-aware truncate
func trunc2(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

func scroll(cur, off, rows int) int {
	if cur < off {
		off = cur
	}
	if cur >= off+rows {
		off = cur - rows + 1
	}
	return max(0, off)
}

func fmtDur(s float64) string {
	if s <= 0 || math.IsNaN(s) {
		return "--:--"
	}
	n := int(s)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%02d:%02d", n/60, n%60)
}

// fmtDurShort fits the 6-cell duration column: "04:21", "2h26"
func fmtDurShort(s int) string {
	if s >= 3600 {
		return fmt.Sprintf("%dh%02d", s/3600, s/60%60)
	}
	return fmtDur(float64(s))
}
