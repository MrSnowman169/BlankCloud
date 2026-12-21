package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Phone link: the BlankCloud Android app pairs with this player over the local
// network and becomes its remote control and karaoke screen; one key hands the
// playing track over to the phone with its position.
//
// The player runs a small HTTP server (JSON, no TLS: home network only). Every
// request carries the secret from the QR code; besides it, only the one paired
// phone is served — pairing a new phone replaces the old one. Nothing here touches
// the model from another goroutine: handlers post a function to the UI loop
// (linkDo) and wait for it, and the state the phone polls is a snapshot the tick
// publishes.

const (
	linkPortBase = 47823
	linkProto    = 1
	linkRepo     = "github.com/MrSnowman169/BlankCloud-mobile/releases"
)

// linkTrack is a Track on the wire (same short keys as library.json)
type linkTheme struct {
	Name string `json:"name"`
	A    string `json:"a"`
	B    string `json:"b"`
	C    string `json:"c"`
	Text string `json:"text"`
	Dim  string `json:"dim"`
	Deep string `json:"deep"`
	Play string `json:"play"`
}

type linkState struct {
	V         int       `json:"v"`
	Name      string    `json:"name"`    // this computer
	Version   string    `json:"version"` // BlankCloud version
	Track     *Track    `json:"track"`
	Key       string    `json:"key"` // identity of the playing track
	Playing   bool      `json:"playing"`
	Paused    bool      `json:"paused"`
	Buffering bool      `json:"buffering"`
	Pos       float64   `json:"pos"`
	Dur       float64   `json:"dur"`
	At        int64     `json:"at"` // unix ms when pos was taken
	Vol       int       `json:"vol"`
	Shuffle   bool      `json:"shuffle"`
	Repeat    int       `json:"repeat"`
	Wave      bool      `json:"wave"`
	Liked     bool      `json:"liked"`
	QName     string    `json:"qName"`
	QIdx      int       `json:"qIdx"`
	QLen      int       `json:"qLen"`
	QRev      int       `json:"qRev"`   // changes when the queue does
	LibRev    int       `json:"libRev"` // changes when the playlists do
	Theme     linkTheme `json:"theme"`
	Style     string    `json:"style"`
	Lang      string    `json:"lang"`
	Karaoke   bool      `json:"karaoke"`
	Handoff   int64     `json:"handoff"`   // id of a track waiting to be taken over, 0 = none
	Transfer  int64     `json:"transfer"`  // id of a downloads transfer waiting for the phone (U), 0 = none
	Downloads bool      `json:"downloads"` // this PC serves /v1/downloads (the fork's phone app reads them)
	Rev       int       `json:"rev"`       // changes on anything but pos
}

// linkHandoff: "continue on the phone" — what was playing, where, and from what
type linkHandoff struct {
	ID      int64   `json:"id"`
	Tracks  []Track `json:"tracks"`
	Index   int     `json:"index"`
	Pos     float64 `json:"pos"`
	Name    string  `json:"name"` // playlist / album / wave it came from
	Wave    bool    `json:"wave"`
	Shuffle bool    `json:"shuffle"`
	Repeat  int     `json:"repeat"`
}

type evLinkDo struct {
	fn   func(m *model) tea.Cmd
	done chan struct{}
}

var link struct {
	mu       sync.Mutex
	srv      *http.Server
	port     int
	send     func(any)
	state    linkState
	stateJS  []byte
	waiters  []chan struct{} // long-polls waiting for a new rev
	pairing  bool            // the QR screen is open: a new phone may pair
	firewall string          // the firewall found running when the QR screen opened
	seen     time.Time       // last request of the paired phone
	cfg      *Config
}

func linkToken(cfg *Config) string {
	if cfg.LinkToken == "" {
		b := make([]byte, 10)
		rand.Read(b)
		cfg.LinkToken = strings.ToUpper(hex.EncodeToString(b))
		cfg.Save()
	}
	return cfg.LinkToken
}

// startLink starts the server (once). It only listens when a phone is paired or
// the pairing screen is open, so a player that never used the feature opens no port.
func startLink(cfg *Config, send func(any)) {
	restoreDownloadRequest(cfg) // a transfer asked for before a restart still waits for the phone
	link.mu.Lock()
	link.cfg, link.send = cfg, send
	link.mu.Unlock()
	if cfg.LinkPhone != "" {
		linkListen()
	}
}

func linkListen() error {
	link.mu.Lock()
	defer link.mu.Unlock()
	if link.srv != nil {
		return nil
	}
	linkToken(link.cfg)
	var ln net.Listener
	var err error
	for p := linkPortBase; p < linkPortBase+20; p++ {
		if ln, err = net.Listen("tcp4", ":"+strconv.Itoa(p)); err == nil {
			link.port = p
			break
		}
	}
	if ln == nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/pair", linkPair)
	mux.HandleFunc("/v1/state", linkAuth(linkGetState))
	mux.HandleFunc("/v1/cmd", linkAuth(linkCmd))
	mux.HandleFunc("/v1/queue", linkAuth(linkQueue))
	mux.HandleFunc("/v1/library", linkAuth(linkLibrary))
	mux.HandleFunc("/v1/lyrics", linkAuth(linkLyrics))
	mux.HandleFunc("/v1/search", linkAuth(linkSearch))
	mux.HandleFunc("/v1/handoff", linkAuth(linkGetHandoff))
	mux.HandleFunc("/v1/downloads", linkAuth(linkDownloadList))
	mux.HandleFunc("/v1/downloads/received", linkAuth(linkDownloadsReceived))
	mux.HandleFunc("/v1/downloads/", linkAuth(linkDownloadAudio))
	link.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go link.srv.Serve(ln)
	go linkBeacon(link.port)
	return nil
}

func stopLink() {
	link.mu.Lock()
	srv := link.srv
	link.srv = nil
	link.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
}

// linkBeacon answers the phone's UDP broadcast, so it finds the computer again
// after the router handed out another address. The answer carries no secret.
func linkBeacon(port int) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: linkPortBase})
	if err != nil {
		return
	}
	defer c.Close()
	buf := make([]byte, 256)
	for {
		n, addr, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if strings.HasPrefix(string(buf[:n]), "BLANKCLOUD?") {
			link.mu.Lock()
			id := linkID(link.cfg)
			link.mu.Unlock()
			c.WriteToUDP([]byte(fmt.Sprintf("BLANKCLOUD! %d %s", port, id)), addr)
		}
	}
}

// linkID: public id of this computer (derived from the secret, does not reveal it)
func linkID(cfg *Config) string {
	t := linkToken(cfg)
	return t[len(t)-8:]
}

// linkIface: what linkAddrs needs of a network interface
type linkIface struct {
	name  string
	flags net.Flags
	ips   []net.IP
}

func linkAddrs() []string {
	var all []linkIface
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		li := linkIface{name: i.Name, flags: i.Flags}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok {
				li.ips = append(li.ips, n.IP)
			}
		}
		all = append(all, li)
	}
	return rankLinkAddrs(all)
}

// linkVirtual: interfaces a phone on the Wi-Fi cannot reach the PC through
var linkVirtual = []string{"hamachi", "radmin", "vethernet", "virtualbox", "vmware", "docker", "wsl", "hyper-v", "tailscale", "zerotier", "wireguard", "openvpn", "tap-", "tun", "vpn"}

// rankLinkAddrs puts the address of the real home network first (the QR code holds only two):
// VPNs, Hamachi / Radmin, Docker, VirtualBox / VMware, WSL and point-to-point links go
// last, private addresses before public ones; link-local and loopback are left out.
// (2.20, after the pristenskiiMichail fork)
func rankLinkAddrs(ifs []linkIface) []string {
	type candidate struct {
		ip   string
		rank int
	}
	var candidates []candidate
	for _, i := range ifs {
		if i.flags&net.FlagUp == 0 || i.flags&net.FlagLoopback != 0 {
			continue
		}
		name, rank := strings.ToLower(i.name), 0
		for _, v := range linkVirtual {
			if strings.Contains(name, v) {
				rank = 2
				break
			}
		}
		if i.flags&net.FlagPointToPoint != 0 {
			rank = 2
		}
		for _, raw := range i.ips {
			ip := raw.To4()
			if ip == nil || !ip.IsGlobalUnicast() {
				continue
			}
			r := rank
			if !ip.IsPrivate() {
				r++
			}
			candidates = append(candidates, candidate{ip.String(), r})
		}
	}
	sort.SliceStable(candidates, func(a, b int) bool { return candidates[a].rank < candidates[b].rank })
	var out []string
	seen := make(map[string]bool)
	for _, c := range candidates {
		if !seen[c.ip] {
			seen[c.ip] = true
			out = append(out, c.ip)
		}
	}
	return out
}

func linkHost() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "PC"
	}
	return h
}

// linkURL is what the QR code holds: "BC:<port>:<secret>:<ip>[/<ip>]". Only digits,
// capitals and ". / :" — the QR "alphanumeric" mode — so the code stays small
// enough for an 80×24 terminal.
func linkURL(cfg *Config) string {
	link.mu.Lock()
	port := link.port
	link.mu.Unlock()
	ips := linkAddrs()
	if len(ips) > 2 {
		ips = ips[:2]
	}
	return "BC:" + strconv.Itoa(port) + ":" + linkToken(cfg) + ":" + strings.Join(ips, "/")
}

// ---------- HTTP ----------

func linkJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func linkTokenOK(r *http.Request) bool {
	link.mu.Lock()
	want := link.cfg.LinkToken
	link.mu.Unlock()
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func linkAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link.mu.Lock()
		phone := link.cfg.LinkPhone
		link.mu.Unlock()
		dev := r.Header.Get("X-Device")
		if !linkTokenOK(r) || dev == "" || dev != phone {
			linkJSON(w, http.StatusUnauthorized, map[string]string{"error": "unpaired"})
			return
		}
		link.mu.Lock()
		link.seen = time.Now()
		link.mu.Unlock()
		h(w, r)
	}
}

// linkDo runs fn on the UI loop and waits for it
func linkDo(fn func(m *model) tea.Cmd) bool {
	link.mu.Lock()
	send := link.send
	link.mu.Unlock()
	if send == nil {
		return false
	}
	done := make(chan struct{})
	go send(evLinkDo{fn, done})
	select {
	case <-done:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

// POST /v1/pair {id, name, haveYT, haveSC} — only while the QR screen is open, or
// from the phone that is paired already (it re-reads the keys after a reinstall).
func linkPair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	link.mu.Lock()
	open, phone := link.pairing, link.cfg.LinkPhone
	link.mu.Unlock()
	if !linkTokenOK(r) || req.ID == "" || len(req.ID) > 64 {
		linkJSON(w, http.StatusUnauthorized, map[string]string{"error": "token"})
		return
	}
	if !open && req.ID != phone {
		linkJSON(w, http.StatusForbidden, map[string]string{"error": "closed"})
		return
	}
	var out map[string]any
	linkDo(func(m *model) tea.Cmd {
		if m.cfg.LinkPhone != req.ID { // another phone: a transfer meant for the old one is not its
			downloadRequest.Store(0)
		}
		m.cfg.LinkPhone, m.cfg.LinkPhoneName = req.ID, sanitize(trunc(req.Name, 40))
		m.cfg.Save()
		if m.linkScreen {
			m.closeLink()
			m.setStatus(okMsg(Tf("link.paired", m.cfg.LinkPhoneName)))
		}
		out = map[string]any{
			"v": linkProto, "name": linkHost(), "id": linkID(m.cfg), "version": AppVersion,
			// the phone gets the keys this player works with, so nothing is typed twice
			"youtube_api_key": m.cfg.YouTubeAPIKey, "soundcloud_client_id": m.cfg.SoundCloudClientID,
		}
		return nil
	})
	link.mu.Lock()
	link.pairing, link.seen = false, time.Now()
	link.mu.Unlock()
	linkJSON(w, 200, out)
}

// GET /v1/state?rev=N&wait=25 — answers at once when the state differs from rev N,
// otherwise holds the request until it changes (long poll)
func linkGetState(w http.ResponseWriter, r *http.Request) {
	rev, _ := strconv.Atoi(r.URL.Query().Get("rev"))
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	wait = min(wait, 30)
	link.mu.Lock()
	if wait > 0 && link.state.Rev == rev {
		ch := make(chan struct{})
		link.waiters = append(link.waiters, ch)
		link.mu.Unlock()
		select {
		case <-ch:
		case <-time.After(time.Duration(wait) * time.Second):
		case <-r.Context().Done():
			return
		}
		link.mu.Lock()
	}
	st := link.state
	link.mu.Unlock()
	// the position is always fresh, whatever woke the request
	linkJSON(w, 200, st)
}

type linkCmdReq struct {
	Act    string  `json:"act"`
	V      float64 `json:"v"`
	Pl     int     `json:"pl"`
	I      int     `json:"i"`
	Name   string  `json:"name"`
	Tracks []Track `json:"tracks"`
}

// POST /v1/cmd
func linkCmd(w http.ResponseWriter, r *http.Request) {
	var c linkCmdReq
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&c) != nil {
		linkJSON(w, 400, map[string]string{"error": "json"})
		return
	}
	ok := true
	linkDo(func(m *model) tea.Cmd {
		switch c.Act {
		case "play", "next", "prev", "shuffle", "repeat", "wave":
			_, cmd := m.doAction(c.Act)
			return cmd
		case "pause": // explicit state, so a repeated tap cannot toggle twice
			if m.player != nil && m.playing && m.paused != (c.V != 0) {
				m.player.TogglePause()
			}
		case "like":
			if np := m.nowPlaying(); np != nil {
				m.toggleLike(*np)
			}
		case "seek":
			if m.player != nil && m.playing {
				m.player.SeekAbs(max(0, c.V))
			}
		case "vol":
			m.setVol(int(c.V))
		case "karaoke":
			if m.karaoke != (c.V != 0) {
				m.toggleKaraoke()
			}
		case "queue": // jump inside the current queue
			if c.I >= 0 && c.I < len(m.queue) {
				m.qIdx = c.I
				return m.start()
			}
			ok = false
		case "list": // play a playlist of the library from track i
			if c.Pl >= 0 && c.Pl < len(m.lib.Playlists) {
				return m.playFrom(m.lib.Playlists[c.Pl], c.I)
			}
			ok = false
		case "tracks": // play tracks the phone sent (search results, phone → computer)
			if len(c.Tracks) > 0 && len(c.Tracks) <= 2000 {
				for i := range c.Tracks {
					c.Tracks[i] = cleanLinkTrack(c.Tracks[i])
				}
				name := sanitize(trunc(c.Name, 60))
				if name == "" {
					name = T("link.fromPhone")
				}
				cmd := m.playFrom(&Playlist{Name: name, Tracks: c.Tracks}, c.I)
				if c.V > 0 && m.player != nil {
					m.linkSeek = c.V // applied when the track has loaded
				}
				return cmd
			}
			ok = false
		case "addlist": // a playlist sent from the phone: added, or replaced when the name is already there
			name := sanitize(trunc(c.Name, 60))
			if name == "" || len(c.Tracks) == 0 || len(c.Tracks) > 5000 {
				ok = false
				break
			}
			var ts []Track
			for _, t := range c.Tracks {
				if t = cleanLinkTrack(t); t.URL != "" || t.Query != "" || t.Title != "" {
					ts = append(ts, t)
				}
			}
			at := -1
			for i, p := range m.lib.Playlists {
				if i > 0 && p.Name == name {
					at = i
				}
			}
			if c.I == 1 && len(m.lib.Playlists) > 0 { // the phone's Liked joins the computer's Liked
				liked := m.lib.Playlists[0]
				have := map[string]bool{}
				for _, t := range liked.Tracks {
					have[trackKey(t)] = true
				}
				for _, t := range ts {
					if !have[trackKey(t)] {
						have[trackKey(t)] = true
						liked.Tracks = append(liked.Tracks, t)
					}
				}
				name = liked.Name
			} else if at < 0 {
				m.lib.Playlists = append(m.lib.Playlists, &Playlist{Name: name, Tracks: ts})
			} else {
				m.lib.Playlists[at].Tracks = ts
			}
			m.lib.Save()
			m.setStatus(okMsg(Tf("link.gotList", name, len(ts))))
		case "taken": // the phone took the handoff over
			linkClearHandoff(int64(c.V))
		default:
			ok = false
		}
		return nil
	})
	if !ok {
		linkJSON(w, 400, map[string]string{"error": "bad command"})
		return
	}
	linkJSON(w, 200, map[string]bool{"ok": true})
}

// cleanLinkTrack: tracks coming from the phone are outside text like any other
func cleanLinkTrack(t Track) Track {
	t.Title, t.Artist = sanitize(trunc(t.Title, 300)), sanitize(trunc(t.Artist, 300))
	if u, err := url.Parse(t.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		t.URL = "" // mpv must never be handed a file path or another scheme
	}
	if u, err := url.Parse(t.Cover); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		t.Cover = ""
	}
	t.Kind, t.Info = "", ""
	return t
}

func linkQueue(w http.ResponseWriter, r *http.Request) {
	var out map[string]any
	linkDo(func(m *model) tea.Cmd {
		out = map[string]any{"rev": m.linkQRev, "name": m.qName, "index": m.qIdx,
			"tracks": append([]Track{}, m.queue...)}
		if !m.playing {
			out["index"] = -1
		}
		return nil
	})
	linkJSON(w, 200, out)
}

func linkLibrary(w http.ResponseWriter, r *http.Request) {
	var out map[string]any
	linkDo(func(m *model) tea.Cmd {
		pls := make([]Playlist, len(m.lib.Playlists))
		for i, p := range m.lib.Playlists {
			pls[i] = *p
			if pls[i].Tracks == nil { // an empty playlist goes out as [], not null: the phone cannot read null
				pls[i].Tracks = []Track{}
			}
		}
		b, _ := json.Marshal(pls) // a copy: the handler writes it after the UI loop moved on
		out = map[string]any{"rev": m.linkLibRev, "playlists": json.RawMessage(b)}
		return nil
	})
	linkJSON(w, 200, out)
}

// GET /v1/lyrics — lyrics of the playing track: state loading | none | ok
func linkLyrics(w http.ResponseWriter, r *http.Request) {
	type line struct {
		At   float64 `json:"at"`
		Text string  `json:"text"`
	}
	out := map[string]any{"state": "none", "key": ""}
	linkDo(func(m *model) tea.Cmd {
		np := m.nowPlaying()
		if np == nil {
			return nil
		}
		key := trackKey(*np)
		out["key"] = key
		m.linkLyr = time.Now() // keeps lyricsCmd loading them while the phone shows karaoke
		l, ok := m.lyr[key]
		switch {
		case !ok || l == nil:
			out["state"] = "loading"
		case len(l.lines) > 0:
			ls := make([]line, len(l.lines))
			for i, x := range l.lines {
				ls[i] = line{x.at, x.text}
			}
			out["state"], out["synced"], out["lines"] = "ok", l.synced, ls
		}
		return nil
	})
	linkJSON(w, 200, out)
}

// GET /v1/search?q=…&src=ytm|yt|sc — the computer searches, the phone shows
func linkSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	src := r.URL.Query().Get("src")
	if q == "" || len(q) > 200 {
		linkJSON(w, 400, map[string]string{"error": "q"})
		return
	}
	var cfg Config
	linkDo(func(m *model) tea.Cmd {
		cfg = *m.cfg
		if src == "" {
			src = m.searchSrc
		}
		return nil
	})
	cfg.SearchLimit = 30
	msg, _ := runSearch(&cfg, src, q).(searchMsg)
	if msg.err != nil {
		linkJSON(w, 502, map[string]string{"error": firstLine(msg.err.Error())})
		return
	}
	ts := []Track{}
	for _, t := range msg.tracks {
		if t.Kind == "" {
			ts = append(ts, t)
		}
	}
	linkJSON(w, 200, map[string]any{"src": msg.src, "tracks": ts})
}

// ---------- handoff: continue on the phone ----------

func handoffPath() string { return filepath.Join(dataDir(), "handoff.json") }

func loadHandoff() *linkHandoff {
	b, err := os.ReadFile(handoffPath())
	if err != nil {
		return nil
	}
	h := &linkHandoff{}
	if json.Unmarshal(b, h) != nil || h.ID == 0 || len(h.Tracks) == 0 {
		return nil
	}
	return h
}

func linkClearHandoff(id int64) {
	if h := loadHandoff(); h != nil && (id == 0 || h.ID == id) {
		os.Remove(handoffPath())
	}
}

func linkGetHandoff(w http.ResponseWriter, r *http.Request) {
	h := loadHandoff()
	if h == nil {
		linkJSON(w, 200, map[string]any{"id": 0})
		return
	}
	linkJSON(w, 200, h)
}

// toPhone: the "continue on the phone" key. The track, its position and what it was
// played from are left for the phone; it takes them at once when the app is open,
// or the next time it starts — the handoff waits on disk until then.
func (m *model) toPhone() {
	if m.cfg.LinkPhone == "" {
		m.setStatus(errMsg(T("link.noPhone")))
		return
	}
	np := m.nowPlaying()
	if np == nil {
		m.setStatus(errMsg(T("link.nothing")))
		return
	}
	if isLocal(*np) || np.Source == "sub" { // the phone can't reach this computer's files or the server's login
		m.setStatus(errMsg(T("link.localNo")))
		return
	}
	// a long queue is cut around the playing track: the phone needs what comes next
	lo, hi := max(0, m.qIdx-50), min(len(m.queue), m.qIdx+450)
	h := linkHandoff{ID: time.Now().UnixMilli(), Tracks: append([]Track{}, m.queue[lo:hi]...), Index: m.qIdx - lo,
		Pos: m.pos, Name: m.qName, Wave: m.wv.on, Shuffle: m.shuffle, Repeat: m.repeat}
	b, _ := json.Marshal(h)
	if err := os.WriteFile(handoffPath(), b, 0o600); err != nil {
		m.setStatus(errMsg(err.Error()))
		return
	}
	if m.player != nil && !m.paused {
		m.player.TogglePause()
	}
	link.mu.Lock()
	online := time.Since(link.seen) < 40*time.Second
	link.mu.Unlock()
	if online {
		m.setStatus(okMsg(Tf("link.sent", m.cfg.LinkPhoneName)))
	} else {
		m.setStatus(okMsg(Tf("link.waiting", m.cfg.LinkPhoneName)))
	}
}

// ---------- the model's side ----------

func (m *model) toggleLike(t Track) {
	liked := m.lib.Playlists[0]
	for i, x := range liked.Tracks {
		if trackKey(x) == trackKey(t) {
			liked.Tracks = append(liked.Tracks[:i], liked.Tracks[i+1:]...)
			m.lib.Save()
			return
		}
	}
	m.addTo(liked, t)
}

// syncLink publishes the state the phone reads (every tick; cheap when nothing changed)
func (m *model) syncLink(now time.Time) {
	link.mu.Lock()
	on := link.srv != nil
	link.mu.Unlock()
	if !on {
		return
	}
	// the queue and the library are compared by a cheap fingerprint
	qf := fmt.Sprintf("%d|%s", len(m.queue), m.qName)
	if n := len(m.queue); n > 0 {
		qf += trackKey(m.queue[0]) + trackKey(m.queue[n-1])
	}
	if qf != m.linkQF {
		m.linkQF = qf
		m.linkQRev++
	}
	lf := strconv.Itoa(len(m.lib.Playlists))
	for _, p := range m.lib.Playlists {
		lf += "|" + p.Name + ":" + strconv.Itoa(len(p.Tracks))
	}
	if lf != m.linkLF {
		m.linkLF = lf
		m.linkLibRev++
	}

	st := linkState{V: linkProto, Name: linkHost(), Version: AppVersion, Vol: m.vol, Shuffle: m.shuffle,
		Repeat: m.repeat, Wave: m.wv.on, QName: m.qName, QIdx: m.qIdx, QLen: len(m.queue), QRev: m.linkQRev,
		LibRev: m.linkLibRev, Style: curStyle(m.cfg).id, Lang: langCodes[lang], Karaoke: m.karaoke,
		Theme: linkTheme{th.Name, hexOf(th.A), hexOf(th.B), hexOf(th.C), th.Text, th.Dim, th.Deep, th.Play}}
	if t := m.nowPlaying(); t != nil {
		c := *t
		st.Track, st.Key = &c, trackKey(c)
		st.Playing, st.Paused, st.Buffering = true, m.paused, m.buffering
		st.Dur = max(0, m.dur)
		for _, x := range m.lib.Playlists[0].Tracks {
			if trackKey(x) == st.Key {
				st.Liked = true
				break
			}
		}
	}
	if now.Sub(m.linkHOAt) > 2*time.Second { // the handoff file is looked at rarely
		m.linkHOAt, m.linkHO = now, 0
		if h := loadHandoff(); h != nil {
			m.linkHO = h.ID
		}
	}
	st.Handoff = m.linkHO
	st.Transfer, st.Downloads = downloadRequest.Load(), true

	link.mu.Lock()
	prev := link.state
	st.Rev = prev.Rev
	cmp := prev
	cmp.Pos, cmp.At = 0, 0
	if st.Track != nil && prev.Track != nil && *st.Track == *prev.Track {
		cmp.Track = st.Track // same track: compare by value, not by pointer
	}
	// a seek counts as a change, the normal run of the position does not
	jump := false
	if st.Playing && prev.Playing && st.Key == prev.Key {
		want := prev.Pos
		if !prev.Paused {
			want += float64(now.UnixMilli()-prev.At) / 1000
		}
		jump = m.pos-want > 2 || want-m.pos > 2
	}
	if st != cmp || jump {
		st.Rev++
	}
	st.Pos, st.At = max(0, m.pos), now.UnixMilli()
	link.state = st
	if st.Rev != prev.Rev {
		for _, ch := range link.waiters {
			close(ch)
		}
		link.waiters = nil
	}
	link.mu.Unlock()
}

func hexOf(c [3]float64) string {
	return fmt.Sprintf("#%02X%02X%02X", int(clamp(c[0])), int(clamp(c[1])), int(clamp(c[2])))
}

// openLink: Settings → Link phone. Opens the port and shows the QR code.
// linkFirewallHint: what to tell the user when the phone cannot reach this computer.
// On Linux the command fits the firewall that is running (ufw, firewalld, or ufw's as
// the common case); the answer is found once, when the QR screen opens.
func linkFirewallHint() (hint, cmd string) {
	link.mu.Lock()
	port, fw := link.port, link.firewall
	link.mu.Unlock()
	switch runtime.GOOS {
	case "windows":
		return T("link.fwWin"), ""
	case "darwin":
		return T("link.fwMac"), ""
	}
	p := strconv.Itoa(port)
	if fw == "firewalld" {
		return T("link.fw"), "sudo firewall-cmd --add-port=" + p + "/tcp --add-port=" + p + "/udp --permanent && sudo firewall-cmd --reload"
	}
	return T("link.fw"), "sudo ufw allow " + p
}

func detectFirewall() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	for _, name := range []string{"firewalld", "ufw"} {
		if out, _ := exec.Command("systemctl", "is-active", name).Output(); strings.TrimSpace(string(out)) == "active" {
			return name
		}
	}
	return ""
}

func (m *model) openLink() {
	if err := linkListen(); err != nil {
		m.setStatus(errMsg(T("link.portErr") + ": " + err.Error()))
		return
	}
	fw := detectFirewall()
	link.mu.Lock()
	link.pairing = true
	link.firewall = fw
	link.mu.Unlock()
	m.linkScreen, m.settings, m.help = true, false, false
	m.linkOpened = time.Now()
}

func (m *model) closeLink() {
	link.mu.Lock()
	link.pairing = false
	link.mu.Unlock()
	m.linkScreen, m.linkNotice = false, ""
	if m.linkImage != "" { // the big QR picture holds the pairing secret: not left lying around
		os.Remove(m.linkImage)
		m.linkImage = ""
	}
}

// unlinkPhone forgets the phone and makes the old QR code useless
func (m *model) unlinkPhone() {
	m.cfg.LinkPhone, m.cfg.LinkPhoneName, m.cfg.LinkToken = "", "", ""
	downloadRequest.Store(0)
	m.cfg.Save()
	os.Remove(handoffPath())
	stopLink()
	m.setStatus(okMsg(T("link.unlinked")))
}
