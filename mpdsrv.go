package main

import (
	"bufio"
	"fmt"
	"hash/fnv"
	"math/rand"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// The mpd protocol (2.20, Settings → Sound → "mpd server"): BlankCloud answers mpd clients
// — mpc, ncmpcpp, ymuse, Cantata, M.A.L.P., desktop widgets — as if it were mpd, so they
// can play, pause, skip, change the volume, see and edit the queue and load your playlists.
// The sound is still BlankCloud's own mpv: YouTube, the wave and the equalizer keep working.
// It listens on 127.0.0.1 only (no password: nothing outside this computer reaches it),
// port 6600 or "mpd_port" from config.json. Off by default.

const mpdVersion = "0.23.5"

var mpd struct {
	mu   sync.Mutex
	ln   net.Listener
	addr string
	send func(any)
	// the queue version clients compare (plchanges): grows when the queue changes
	ver   int
	lastQ uint64
}

func mpdPort(cfg *Config) int {
	if cfg.MPDPort > 0 && cfg.MPDPort < 65536 {
		return cfg.MPDPort
	}
	return 6600
}

// startMPD opens the port; send delivers work to the UI loop (prog.Send)
func startMPD(cfg *Config, send func(any)) error {
	mpd.mu.Lock()
	defer mpd.mu.Unlock()
	mpd.send = send
	if mpd.ln != nil {
		return nil
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(mpdPort(cfg)))
	if err != nil {
		return err
	}
	mpd.ln, mpd.addr = ln, ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go mpdServe(c)
		}
	}()
	return nil
}

func stopMPD() {
	mpd.mu.Lock()
	ln := mpd.ln
	mpd.ln, mpd.addr = nil, ""
	mpd.mu.Unlock()
	if ln != nil {
		ln.Close()
	}
}

func mpdAddr() string {
	mpd.mu.Lock()
	defer mpd.mu.Unlock()
	return mpd.addr
}

// mpdDo runs fn on the UI loop and waits for it (like linkDo)
func mpdDo(fn func(m *model) tea.Cmd) bool {
	mpd.mu.Lock()
	send := mpd.send
	mpd.mu.Unlock()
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

// ---------- what the clients see ----------

type mpdSnap struct {
	state                 string // play | pause | stop
	vol, cur, next        int    // cur / next: queue positions, -1 none
	random, repeat, singl bool
	elapsed, dur          float64
	queue                 []Track
	ver                   int
	lists                 []*Playlist // your playlists (copies of the names and tracks)
}

// subsystems: a fingerprint per idle subsystem; a changed one wakes the idle clients
func (s mpdSnap) subsystems() map[string]string {
	key := ""
	if s.cur >= 0 && s.cur < len(s.queue) {
		key = trackKey(s.queue[s.cur])
	}
	var pl strings.Builder
	for _, p := range s.lists {
		fmt.Fprintf(&pl, "%s/%d|", p.Name, len(p.Tracks))
	}
	return map[string]string{
		"player":          fmt.Sprint(s.state, s.cur, key),
		"mixer":           strconv.Itoa(s.vol),
		"options":         fmt.Sprint(s.random, s.repeat, s.singl),
		"playlist":        strconv.Itoa(s.ver),
		"stored_playlist": pl.String(),
	}
}

// snap reads the state on the UI loop
func (m *model) mpdSnap() mpdSnap {
	s := mpdSnap{state: "stop", vol: m.vol, cur: -1, next: -1, random: m.shuffle,
		repeat: m.repeat == 1 || m.repeat == 3, singl: m.repeat == 2,
		queue: append([]Track(nil), m.queue...)}
	if m.playing && m.qIdx < len(m.queue) {
		s.state, s.cur, s.elapsed, s.dur = "play", m.qIdx, m.pos, m.dur
		if m.paused {
			s.state = "pause"
		}
		s.next = m.nextIdx
	} else if len(m.queue) > 0 && m.qIdx < len(m.queue) {
		s.cur = m.qIdx // stopped: the song that would play
	}
	h := fnv.New64a()
	for _, t := range m.queue {
		h.Write([]byte(trackKey(t) + "\x00"))
	}
	mpd.mu.Lock()
	if q := h.Sum64(); q != mpd.lastQ || mpd.ver == 0 {
		mpd.lastQ = q
		mpd.ver++
	}
	s.ver = mpd.ver
	mpd.mu.Unlock()
	for _, p := range m.lib.Playlists {
		s.lists = append(s.lists, &Playlist{Name: p.Name, Tracks: append([]Track(nil), p.Tracks...)})
	}
	return s
}

func mpdSnapshot() (mpdSnap, bool) {
	var s mpdSnap
	ok := mpdDo(func(m *model) tea.Cmd { s = m.mpdSnap(); return nil })
	return s, ok
}

// mpdFile: the "file" of a track (an address mpv can open)
func mpdFile(t Track) string {
	if t.URL != "" && !t.isSegment() && t.Source != "sub" {
		return t.URL
	}
	return t.PlayURL()
}

func mpdSong(b *strings.Builder, t Track, pos int) {
	fmt.Fprintf(b, "file: %s\n", mpdLine(mpdFile(t)))
	if t.Artist != "" {
		fmt.Fprintf(b, "Artist: %s\n", mpdLine(t.Artist))
	}
	fmt.Fprintf(b, "Title: %s\n", mpdLine(t.Title))
	if t.Duration > 0 {
		fmt.Fprintf(b, "Time: %d\nduration: %d.000\n", t.Duration, t.Duration)
	}
	if pos >= 0 {
		fmt.Fprintf(b, "Pos: %d\nId: %d\n", pos, pos+1)
	}
}

// mpdLine: a value on one line (the protocol has no escapes for new lines)
func mpdLine(s string) string { return strings.NewReplacer("\n", " ", "\r", " ").Replace(s) }

// ---------- the connection ----------

type mpdErr struct {
	code int
	msg  string
}

func (e *mpdErr) Error() string { return e.msg }

func mpdArgErr(msg string) error { return &mpdErr{2, msg} }

func mpdServe(c net.Conn) {
	defer c.Close()
	w := bufio.NewWriter(c)
	w.WriteString("OK MPD " + mpdVersion + "\n")
	w.Flush()
	lines := make(chan string)
	go func() { // reading in its own goroutine: idle waits for changes and for "noidle" at once
		defer close(lines)
		sc := bufio.NewScanner(c)
		sc.Buffer(make([]byte, 4096), 64*1024)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	var list []string
	inList, listOK := false, false
	for line := range lines {
		cmd, args := mpdParse(line)
		switch {
		case cmd == "command_list_begin" || cmd == "command_list_ok_begin":
			inList, listOK, list = true, cmd == "command_list_ok_begin", nil
			continue
		case inList && cmd != "command_list_end":
			list = append(list, line)
			continue
		case cmd == "command_list_end":
			inList = false
			failed := false
			for i, l := range list {
				c2, a2 := mpdParse(l)
				out, err := mpdRun(c2, a2)
				if err != nil {
					mpdAck(w, err, i, c2)
					failed = true
					break
				}
				w.WriteString(out)
				if listOK {
					w.WriteString("list_OK\n")
				}
			}
			if !failed {
				w.WriteString("OK\n")
			}
			w.Flush()
			continue
		case cmd == "close":
			return
		case cmd == "idle":
			if !mpdIdle(w, args, lines) {
				return
			}
			continue
		case cmd == "noidle": // not idling: nothing to stop
			w.WriteString("OK\n")
			w.Flush()
			continue
		}
		out, err := mpdRun(cmd, args)
		if err != nil {
			mpdAck(w, err, 0, cmd)
		} else {
			w.WriteString(out + "OK\n")
		}
		w.Flush()
	}
}

func mpdAck(w *bufio.Writer, err error, i int, cmd string) {
	code := 5
	if e, ok := err.(*mpdErr); ok {
		code = e.code
	}
	fmt.Fprintf(w, "ACK [%d@%d] {%s} %s\n", code, i, cmd, err.Error())
	w.Flush()
}

// mpdIdle waits until one of the asked subsystems changes, or "noidle" comes;
// false: the client went away
func mpdIdle(w *bufio.Writer, want []string, lines chan string) bool {
	s, ok := mpdSnapshot()
	if !ok {
		w.WriteString("OK\n")
		w.Flush()
		return true
	}
	before := s.subsystems()
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case l, open := <-lines:
			if !open {
				return false
			}
			if cmd, _ := mpdParse(l); cmd != "noidle" {
				mpdAck(w, &mpdErr{5, "only noidle is allowed while idle"}, 0, cmd)
				return true
			}
			w.WriteString("OK\n")
			w.Flush()
			return true
		case <-tick.C:
			s, ok := mpdSnapshot()
			if !ok {
				continue
			}
			var changed []string
			for k, v := range s.subsystems() {
				if v != before[k] && (len(want) == 0 || containsStr(want, k)) {
					changed = append(changed, k)
				}
			}
			if len(changed) > 0 {
				for _, k := range []string{"playlist", "player", "mixer", "options", "stored_playlist"} {
					if containsStr(changed, k) {
						w.WriteString("changed: " + k + "\n")
					}
				}
				w.WriteString("OK\n")
				w.Flush()
				return true
			}
		}
	}
}

func containsStr(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// mpdParse splits a command line: bare words and "quoted \"strings\""
func mpdParse(line string) (cmd string, args []string) {
	var cur strings.Builder
	in, esc, have := false, false, false
	var parts []string
	for _, r := range line {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case in && r == '\\':
			esc = true
		case r == '"':
			in, have = !in, true
		case !in && (r == ' ' || r == '\t'):
			if have || cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if have || cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	if len(parts) == 0 {
		return "", nil
	}
	return strings.ToLower(parts[0]), parts[1:]
}

// ---------- the commands ----------

var mpdCommands = []string{"add", "addid", "clear", "close", "command_list_begin", "command_list_end", "command_list_ok_begin",
	"commands", "consume", "crossfade", "currentsong", "decoders", "delete", "deleteid", "disableoutput", "enableoutput",
	"find", "findadd", "getvol", "idle", "list", "listplaylist", "listplaylistinfo", "listplaylists", "load", "lsinfo",
	"move", "moveid", "next", "noidle", "notcommands", "outputs", "password", "pause", "ping", "play", "playid", "playlist",
	"playlistid", "playlistinfo", "plchanges", "plchangesposid", "previous", "random", "repeat", "replay_gain_status",
	"search", "searchadd", "seek", "seekcur", "seekid", "setvol", "shuffle", "single", "stats", "status", "stop",
	"tagtypes", "toggleoutput", "urlhandlers", "volume"}

var (
	mpdStart = time.Now()
	randIntn = rand.Intn
)

func mpdInt(args []string, i int) (int, error) {
	if i >= len(args) {
		return 0, mpdArgErr("missing argument")
	}
	v, err := strconv.Atoi(strings.TrimSpace(args[i]))
	if err != nil {
		return 0, mpdArgErr("need an integer: " + args[i])
	}
	return v, nil
}

func mpdBool(args []string) (bool, error) {
	v, err := mpdInt(args, 0)
	return v != 0, err
}

// mpdRange: "5" → 5:6, "2:7" → 2:7, "3:" → 3:n
func mpdRange(arg string, n int) (int, int, error) {
	a, b, isRange := strings.Cut(arg, ":")
	lo, err := strconv.Atoi(a)
	if err != nil || lo < 0 {
		return 0, 0, mpdArgErr("bad song index: " + arg)
	}
	hi := lo + 1
	if isRange {
		hi = n
		if b != "" {
			if hi, err = strconv.Atoi(b); err != nil {
				return 0, 0, mpdArgErr("bad range: " + arg)
			}
		}
	}
	return lo, min(hi, n), nil
}

// on: run fn on the UI loop; its error becomes the command's ACK
func mpdOn(fn func(m *model) (tea.Cmd, error)) error {
	var err error
	if !mpdDo(func(m *model) tea.Cmd {
		var cmd tea.Cmd
		cmd, err = fn(m)
		return cmd
	}) {
		return &mpdErr{5, "the player is busy"}
	}
	return err
}

func mpdRun(cmd string, args []string) (string, error) {
	var b strings.Builder
	switch cmd {
	case "ping", "password", "crossfade", "consume", "enableoutput", "disableoutput", "toggleoutput":
		return "", nil
	case "commands":
		for _, c := range mpdCommands {
			b.WriteString("command: " + c + "\n")
		}
		return b.String(), nil
	case "notcommands", "urlhandlers", "decoders":
		return "", nil
	case "tagtypes":
		if len(args) == 0 {
			return "tagtype: Artist\ntagtype: Title\n", nil
		}
		return "", nil
	case "outputs":
		return "outputid: 0\noutputname: BlankCloud (mpv)\nplugin: mpv\noutputenabled: 1\n", nil
	case "replay_gain_status":
		return "replay_gain_mode: off\n", nil
	case "stats":
		s, _ := mpdSnapshot()
		n := 0
		for _, p := range s.lists {
			n += len(p.Tracks)
		}
		fmt.Fprintf(&b, "artists: 0\nalbums: %d\nsongs: %d\nuptime: %d\nplaytime: 0\ndb_playtime: 0\n", len(s.lists), n, int(time.Since(mpdStart).Seconds()))
		return b.String(), nil
	case "status":
		s, ok := mpdSnapshot()
		if !ok {
			return "", &mpdErr{5, "the player is busy"}
		}
		b01 := func(v bool) int {
			if v {
				return 1
			}
			return 0
		}
		fmt.Fprintf(&b, "volume: %d\nrepeat: %d\nrandom: %d\nsingle: %d\nconsume: 0\nplaylist: %d\nplaylistlength: %d\nmixrampdb: 0.000000\nstate: %s\n",
			min(100, s.vol), b01(s.repeat), b01(s.random), b01(s.singl), s.ver, len(s.queue), s.state)
		if s.cur >= 0 {
			fmt.Fprintf(&b, "song: %d\nsongid: %d\n", s.cur, s.cur+1)
		}
		if s.next >= 0 && s.next < len(s.queue) {
			fmt.Fprintf(&b, "nextsong: %d\nnextsongid: %d\n", s.next, s.next+1)
		}
		if s.state != "stop" {
			fmt.Fprintf(&b, "time: %d:%d\nelapsed: %.3f\nduration: %.3f\n", int(s.elapsed), int(s.dur), s.elapsed, s.dur)
		}
		return b.String(), nil
	case "currentsong":
		s, _ := mpdSnapshot()
		if s.cur >= 0 && s.cur < len(s.queue) {
			mpdSong(&b, s.queue[s.cur], s.cur)
		}
		return b.String(), nil
	case "playlistinfo", "playlistid", "plchanges", "playlist", "plchangesposid":
		s, _ := mpdSnapshot()
		lo, hi := 0, len(s.queue)
		if len(args) > 0 && (cmd == "playlistinfo" || cmd == "playlistid") {
			if cmd == "playlistid" {
				id, err := mpdInt(args, 0)
				if err != nil {
					return "", err
				}
				lo, hi = id-1, id
			} else {
				var err error
				if lo, hi, err = mpdRange(args[0], len(s.queue)); err != nil {
					return "", err
				}
			}
			if lo < 0 || lo >= len(s.queue) {
				return "", &mpdErr{50, "no such song"}
			}
		}
		if cmd == "plchanges" || cmd == "plchangesposid" { // a client up to date gets nothing
			if v, err := mpdInt(args, 0); err == nil && v == s.ver {
				return "", nil
			}
		}
		for i := lo; i < hi; i++ {
			switch cmd {
			case "playlist":
				fmt.Fprintf(&b, "%d:file: %s\n", i, mpdLine(mpdFile(s.queue[i])))
			case "plchangesposid":
				fmt.Fprintf(&b, "cpos: %d\nId: %d\n", i, i+1)
			default:
				mpdSong(&b, s.queue[i], i)
			}
		}
		return b.String(), nil
	case "listplaylists":
		s, _ := mpdSnapshot()
		mod := mpdStart.UTC().Format(time.RFC3339)
		for _, p := range s.lists {
			fmt.Fprintf(&b, "playlist: %s\nLast-Modified: %s\n", mpdLine(p.Name), mod)
		}
		return b.String(), nil
	case "listplaylist", "listplaylistinfo":
		if len(args) == 0 {
			return "", mpdArgErr("missing playlist name")
		}
		s, _ := mpdSnapshot()
		for _, p := range s.lists {
			if p.Name == args[0] {
				for _, t := range p.Tracks {
					if cmd == "listplaylist" {
						b.WriteString("file: " + mpdLine(mpdFile(t)) + "\n")
					} else {
						mpdSong(&b, t, -1)
					}
				}
				return b.String(), nil
			}
		}
		return "", &mpdErr{50, "no such playlist"}
	case "lsinfo":
		if len(args) > 0 && args[0] != "" && args[0] != "/" {
			return "", nil
		}
		return mpdRun("listplaylists", nil)
	case "find", "search", "findadd", "searchadd", "list":
		return mpdFind(cmd, args)
	case "getvol":
		s, _ := mpdSnapshot()
		return fmt.Sprintf("volume: %d\n", min(100, s.vol)), nil
	}
	return "", mpdControl(cmd, args)
}

// mpdControl: the commands that change something
func mpdControl(cmd string, args []string) error {
	switch cmd {
	case "play", "playid":
		pos := -1
		if len(args) > 0 {
			v, err := mpdInt(args, 0)
			if err != nil {
				return err
			}
			pos = v
			if cmd == "playid" {
				pos = v - 1
			}
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if len(m.queue) == 0 {
				return nil, &mpdErr{50, "the queue is empty"}
			}
			if pos < 0 { // no position: go on where it was
				if m.playing {
					if m.paused && m.player != nil {
						m.player.TogglePause()
					}
					return nil, nil
				}
				pos = min(m.qIdx, len(m.queue)-1)
			}
			if pos >= len(m.queue) {
				return nil, &mpdErr{50, "no such song"}
			}
			m.qIdx, m.history, m.errRun, m.wv.on = pos, nil, 0, false
			return m.start(), nil
		})
	case "pause":
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if !m.playing || m.player == nil {
				return nil, nil
			}
			want := !m.paused
			if len(args) > 0 {
				want = args[0] == "1"
			}
			if want != m.paused {
				m.player.TogglePause()
				m.paused = want
			}
			return nil, nil
		})
	case "stop":
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if m.player != nil {
				m.player.Stop()
			}
			m.playing, m.paused = false, false
			return nil, nil
		})
	case "next":
		return mpdOn(func(m *model) (tea.Cmd, error) { m.waveSkipped(); return m.next(false), nil })
	case "previous":
		return mpdOn(func(m *model) (tea.Cmd, error) { return m.prev(), nil })
	case "setvol", "volume":
		v, err := mpdInt(args, 0)
		if err != nil {
			return err
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if cmd == "volume" {
				v += m.vol
			}
			m.setVol(max(0, min(100, v)))
			return nil, nil
		})
	case "seek", "seekid", "seekcur":
		ti := 1
		if cmd == "seekcur" {
			ti = 0
		}
		if ti >= len(args) {
			return mpdArgErr("missing time")
		}
		raw := args[ti]
		sec, err := strconv.ParseFloat(strings.TrimLeft(raw, "+"), 64)
		if err != nil {
			return mpdArgErr("bad time: " + raw)
		}
		rel := cmd == "seekcur" && (strings.HasPrefix(raw, "+") || strings.HasPrefix(raw, "-"))
		song := -1
		if cmd != "seekcur" {
			v, err := mpdInt(args, 0)
			if err != nil {
				return err
			}
			song = v
			if cmd == "seekid" {
				song = v - 1
			}
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if m.player == nil {
				return nil, &mpdErr{5, "no player"}
			}
			if song >= 0 && (song != m.qIdx || !m.playing) {
				if song >= len(m.queue) {
					return nil, &mpdErr{50, "no such song"}
				}
				m.qIdx, m.linkSeek = song, sec // seek once the song has loaded
				return m.start(), nil
			}
			if rel {
				m.player.Seek(sec)
			} else {
				m.player.SeekAbs(sec)
			}
			return nil, nil
		})
	case "random":
		v, err := mpdBool(args)
		if err != nil {
			return err
		}
		return mpdOn(func(m *model) (tea.Cmd, error) { m.shuffle = v; return m.prefetchNext(), nil })
	case "repeat", "single":
		v, err := mpdBool(args)
		if err != nil {
			return err
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			switch {
			case cmd == "single" && v:
				m.repeat = 2
			case cmd == "single" && m.repeat == 2:
				m.repeat = 1
			case cmd == "repeat" && v && m.repeat == 0:
				m.repeat = 1
			case cmd == "repeat" && !v && m.repeat != 2:
				m.repeat = 0
			}
			m.cfg.Repeat = m.repeat
			return m.prefetchNext(), nil
		})
	case "clear":
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if m.player != nil {
				m.player.Stop()
			}
			m.queue, m.qIdx, m.qName, m.history, m.nextIdx = nil, 0, "", nil, -1
			m.playing, m.paused, m.wv.on = false, false, false
			return nil, nil
		})
	case "load":
		if len(args) == 0 {
			return mpdArgErr("missing playlist name")
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			for _, p := range m.lib.Playlists {
				if p.Name == args[0] {
					ts := p.Tracks
					if len(args) > 1 {
						lo, hi, err := mpdRange(args[1], len(ts))
						if err != nil {
							return nil, err
						}
						ts = ts[lo:max(lo, hi)]
					}
					if len(m.queue) == 0 {
						m.qName = p.Name
					}
					return m.mpdAppend(ts), nil
				}
			}
			return nil, &mpdErr{50, "no such playlist"}
		})
	case "add", "addid":
		if len(args) == 0 || args[0] == "" {
			return mpdArgErr("missing uri")
		}
		return mpdOn(func(m *model) (tea.Cmd, error) { return m.mpdAppend([]Track{m.mpdTrackOf(args[0])}), nil })
	case "delete", "deleteid":
		if len(args) == 0 {
			return mpdArgErr("missing song")
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			lo, hi, err := mpdRange(args[0], len(m.queue))
			if cmd == "deleteid" {
				id, e := mpdInt(args, 0)
				lo, hi, err = id-1, id, e
			}
			if err != nil {
				return nil, err
			}
			if lo < 0 || lo >= hi || hi > len(m.queue) {
				return nil, &mpdErr{50, "no such song"}
			}
			return m.mpdDelete(lo, hi), nil
		})
	case "move", "moveid":
		if len(args) < 2 {
			return mpdArgErr("need FROM and TO")
		}
		return mpdOn(func(m *model) (tea.Cmd, error) {
			from, err := mpdInt(args, 0)
			if err != nil {
				return nil, err
			}
			if cmd == "moveid" {
				from--
			}
			to, err := mpdInt(args, 1)
			if err != nil {
				return nil, err
			}
			if from < 0 || from >= len(m.queue) || to < 0 || to >= len(m.queue) {
				return nil, &mpdErr{50, "no such song"}
			}
			cur := m.qIdx
			moveItem(m.queue, from, to)
			switch {
			case cur == from:
				m.qIdx = to
			case from < cur && to >= cur:
				m.qIdx--
			case from > cur && to <= cur:
				m.qIdx++
			}
			m.history = nil
			return m.prefetchNext(), nil
		})
	case "shuffle":
		return mpdOn(func(m *model) (tea.Cmd, error) {
			if len(m.queue) < 2 {
				return nil, nil
			}
			cur := m.queue[min(m.qIdx, len(m.queue)-1)]
			shuffleTracks(m.queue, randIntn)
			for i, t := range m.queue { // the playing song keeps playing: find where it went
				if trackKey(t) == trackKey(cur) {
					m.qIdx = i
				}
			}
			m.history = nil
			return m.prefetchNext(), nil
		})
	}
	return &mpdErr{5, "unknown command \"" + cmd + "\""}
}

// mpdAppend adds tracks to the end of the queue (only playable ones)
func (m *model) mpdAppend(ts []Track) tea.Cmd {
	for _, t := range ts {
		if t.Kind == "" {
			m.queue = append(m.queue, t)
		}
	}
	return m.prefetchNext()
}

// mpdDelete removes queue[lo:hi]; the playing song removed → the next one plays
func (m *model) mpdDelete(lo, hi int) tea.Cmd {
	playingGone := m.playing && m.qIdx >= lo && m.qIdx < hi
	m.queue = append(m.queue[:lo], m.queue[hi:]...)
	switch {
	case m.qIdx >= hi:
		m.qIdx -= hi - lo
	case m.qIdx >= lo:
		m.qIdx = lo
	}
	m.history = nil
	if len(m.queue) == 0 {
		if m.player != nil {
			m.player.Stop()
		}
		m.playing, m.qIdx = false, 0
		return nil
	}
	m.qIdx = min(m.qIdx, len(m.queue)-1)
	if playingGone {
		return m.start()
	}
	return m.prefetchNext()
}

// mpdTrackOf: the track behind a "file" a client sends — one of your library when it
// is there (with its names and cover), a local file, or the address as it is
func (m *model) mpdTrackOf(uri string) Track {
	for _, p := range m.lib.Playlists {
		for _, t := range p.Tracks {
			if mpdFile(t) == uri || t.URL == uri {
				return t
			}
		}
	}
	if p, ok := pathExists(uri); ok && isAudioFile(p) {
		return localTrack(p)
	}
	return Track{Title: filepath.Base(uri), URL: uri}
}

// mpdFind: find / search (and …add) look through your playlists; "list" names the
// artists or titles. Both the old form (TYPE VALUE …) and the filter form
// ((artist == "x")) are read, loosely: every value must be in the artist or the title.
func mpdFind(cmd string, args []string) (string, error) {
	var words []string
	tag := ""
	if cmd == "list" && len(args) > 0 {
		tag, args = strings.ToLower(args[0]), args[1:]
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "(") { // filter expression: the quoted value after the operator
			if j := strings.IndexAny(a, "'\""); j >= 0 {
				v := strings.TrimRight(a[j+1:], ")'\" ")
				words = append(words, v)
			}
			continue
		}
		if i+1 < len(args) { // TYPE VALUE
			low := strings.ToLower(a)
			if low == "sort" || low == "window" || low == "group" {
				i++
				continue
			}
			words = append(words, args[i+1])
			i++
		}
	}
	var b strings.Builder
	var add []Track
	ok := mpdDo(func(m *model) tea.Cmd {
		var found []Track
		if len(words) == 0 {
			for _, p := range m.lib.Playlists {
				found = append(found, p.Tracks...)
			}
		} else {
			found = libFilter(m.lib.Playlists, strings.Join(words, " "))
		}
		seen := map[string]bool{}
		for _, t := range found {
			switch {
			case cmd == "list":
				v := t.Title
				if tag == "artist" || tag == "albumartist" {
					v = t.Artist
				}
				if v != "" && !seen[v] {
					seen[v] = true
					name := map[string]string{"artist": "Artist", "albumartist": "AlbumArtist"}[tag]
					if name == "" {
						name = "Title"
					}
					b.WriteString(name + ": " + mpdLine(v) + "\n")
				}
			case strings.HasSuffix(cmd, "add"):
				add = append(add, t)
			default:
				mpdSong(&b, t, -1)
			}
		}
		if len(add) > 0 {
			return m.mpdAppend(add)
		}
		return nil
	})
	if !ok {
		return "", &mpdErr{5, "the player is busy"}
	}
	return b.String(), nil
}
