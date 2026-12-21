package main

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// mpdTest: a model with a fake mpv (its commands are collected), the mpd server on a
// free port and a connected client
type mpdTest struct {
	t    *testing.T
	m    *model
	mu   sync.Mutex
	mpv  []string
	conn net.Conn
	r    *bufio.Reader
}

func newMPDTest(t *testing.T) *mpdTest {
	m := testModel(t, "legacy", 120, 30)
	a, b := net.Pipe()
	m.player = &Player{conn: a}
	x := &mpdTest{t: t, m: m}
	go func() {
		sc := bufio.NewScanner(b)
		for sc.Scan() {
			x.mu.Lock()
			x.mpv = append(x.mpv, sc.Text())
			x.mu.Unlock()
		}
	}()
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m.cfg.MPDPort = free.Addr().(*net.TCPAddr).Port
	free.Close()
	var loop sync.Mutex // the UI loop: one message at a time
	if err := startMPD(m.cfg, func(msg any) {
		if d, ok := msg.(evLinkDo); ok {
			loop.Lock()
			var cmd tea.Cmd = d.fn(m)
			_ = cmd
			loop.Unlock()
			close(d.done)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopMPD(); a.Close(); b.Close() })
	x.conn, err = net.Dial("tcp4", mpdAddr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.conn.Close() })
	x.r = bufio.NewReader(x.conn)
	if hello := x.line(); !strings.HasPrefix(hello, "OK MPD ") {
		t.Fatalf("greeting %q", hello)
	}
	return x
}

func (x *mpdTest) line() string {
	x.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	l, err := x.r.ReadString('\n')
	if err != nil {
		x.t.Fatalf("read: %v", err)
	}
	return strings.TrimRight(l, "\n")
}

// cmd sends a command and returns the lines up to OK; an ACK fails unless wantAck
func (x *mpdTest) cmd(c string) []string {
	x.t.Helper()
	x.conn.Write([]byte(c + "\n"))
	var out []string
	for {
		l := x.line()
		if l == "OK" {
			return out
		}
		if strings.HasPrefix(l, "ACK") {
			return append(out, l)
		}
		out = append(out, l)
	}
}

func (x *mpdTest) ok(c string) []string {
	x.t.Helper()
	out := x.cmd(c)
	if len(out) > 0 && strings.HasPrefix(out[len(out)-1], "ACK") {
		x.t.Fatalf("%s: %v", c, out)
	}
	return out
}

func field(lines []string, key string) string {
	for _, l := range lines {
		if k, v, ok := strings.Cut(l, ": "); ok && k == key {
			return v
		}
	}
	return ""
}

func TestMPDParse(t *testing.T) {
	cmd, args := mpdParse(`load "♥ Liked" 0:2`)
	if cmd != "load" || len(args) != 2 || args[0] != "♥ Liked" || args[1] != "0:2" {
		t.Fatalf("%q %q", cmd, args)
	}
	if _, a := mpdParse(`find "(artist == \"A b\")"`); len(a) != 1 || a[0] != `(artist == "A b")` {
		t.Fatalf("%q", a)
	}
	if _, a := mpdParse(`add ""`); len(a) != 1 || a[0] != "" {
		t.Fatalf("empty arg: %q", a)
	}
}

func TestMPDQueueAndPlayback(t *testing.T) {
	x := newMPDTest(t)
	if out := x.ok("listplaylists"); field(out, "playlist") != "♥ Liked" || len(out) != 4 {
		t.Fatalf("listplaylists %v", out)
	}
	if out := x.ok(`listplaylistinfo "Road"`); field(out, "Title") != "Four" {
		t.Fatalf("listplaylistinfo %v", out)
	}
	st := x.ok("status")
	if field(st, "state") != "stop" || field(st, "playlistlength") != "0" {
		t.Fatalf("status %v", st)
	}
	ver := field(st, "playlist")
	x.ok(`load "♥ Liked"`)
	x.ok(`load "Road"`)
	st = x.ok("status")
	if field(st, "playlistlength") != "4" || field(st, "playlist") == ver {
		t.Fatalf("after load %v", st)
	}
	if pl := x.ok("playlistinfo"); field(pl, "Title") != "One" || strings.Count(strings.Join(pl, "\n"), "Pos: ") != 4 {
		t.Fatalf("playlistinfo %v", pl)
	}
	x.ok("play 1")
	if !x.m.playing || x.m.qIdx != 1 {
		t.Fatalf("play 1: playing=%v idx=%d", x.m.playing, x.m.qIdx)
	}
	if cs := x.ok("currentsong"); field(cs, "Title") != "Two" || field(cs, "Pos") != "1" {
		t.Fatalf("currentsong %v", cs)
	}
	x.ok("pause 1")
	if !x.m.paused || field(x.ok("status"), "state") != "pause" {
		t.Fatal("pause 1 did not pause")
	}
	x.ok("pause 0")
	if x.m.paused {
		t.Fatal("pause 0 did not resume")
	}
	x.ok("setvol 37")
	if x.m.vol != 37 || field(x.ok("status"), "volume") != "37" {
		t.Fatalf("setvol: %d", x.m.vol)
	}
	x.ok("volume -7")
	if x.m.vol != 30 {
		t.Fatalf("volume -7: %d", x.m.vol)
	}
	x.ok("random 1")
	x.ok("repeat 1")
	if !x.m.shuffle || x.m.repeat != 1 {
		t.Fatalf("random/repeat: %v %d", x.m.shuffle, x.m.repeat)
	}
	x.ok("single 1")
	if x.m.repeat != 2 {
		t.Fatalf("single: %d", x.m.repeat)
	}
	x.ok("random 0")
	// moving and deleting keep the playing song in its place
	x.ok("move 1 3")
	if x.m.qIdx != 3 || x.m.queue[3].Title != "Two" {
		t.Fatalf("move: idx=%d %v", x.m.qIdx, x.m.queue)
	}
	x.ok("delete 0")
	if x.m.qIdx != 2 || x.m.queue[2].Title != "Two" || len(x.m.queue) != 3 {
		t.Fatalf("delete: idx=%d %v", x.m.qIdx, x.m.queue)
	}
	x.ok("next")
	if x.m.qIdx == 2 {
		t.Fatal("next did not move")
	}
	if out := x.cmd("play 99"); !strings.HasPrefix(out[len(out)-1], "ACK [50@0] {play}") {
		t.Fatalf("play 99: %v", out)
	}
	x.ok("stop")
	if x.m.playing || field(x.ok("status"), "state") != "stop" {
		t.Fatal("stop")
	}
	x.ok("clear")
	if len(x.m.queue) != 0 {
		t.Fatal("clear")
	}
}

func TestMPDCommandListAndIdle(t *testing.T) {
	x := newMPDTest(t)
	x.conn.Write([]byte("command_list_ok_begin\nload Road\nstatus\ncommand_list_end\n"))
	var got []string
	for l := x.line(); l != "OK"; l = x.line() {
		got = append(got, l)
	}
	if strings.Count(strings.Join(got, "\n"), "list_OK") != 2 || field(got, "playlistlength") != "1" {
		t.Fatalf("command list: %v", got)
	}
	// a failing command stops the list with ACK carrying its index
	if out := x.cmd("command_list_begin\nping\nfrobnicate\nping\ncommand_list_end"); len(out) != 1 || !strings.HasPrefix(out[0], "ACK [5@1] {frobnicate}") {
		t.Fatalf("failing list: %v", out)
	}
	// idle wakes up when something changes elsewhere (here: the volume from the UI)
	x.conn.Write([]byte("idle mixer player\n"))
	time.Sleep(100 * time.Millisecond)
	mpdDo(func(m *model) tea.Cmd { m.vol = 12; return nil })
	if l := x.line(); l != "changed: mixer" {
		t.Fatalf("idle: %q", l)
	}
	if l := x.line(); l != "OK" {
		t.Fatalf("idle end: %q", l)
	}
	// noidle ends a waiting idle at once
	x.conn.Write([]byte("idle\nnoidle\n"))
	if l := x.line(); l != "OK" {
		t.Fatalf("noidle: %q", l)
	}
	if out := x.ok("ping"); len(out) != 0 {
		t.Fatalf("ping %v", out)
	}
}

func TestMPDFindAndAdd(t *testing.T) {
	x := newMPDTest(t)
	if out := x.ok(`search any "thr"`); field(out, "Title") != "Three" {
		t.Fatalf("search %v", out)
	}
	if out := x.ok(`list artist`); len(out) != 4 || field(out, "Artist") != "A" {
		t.Fatalf("list artist %v", out)
	}
	x.ok(`findadd "(title == 'Four')"`)
	if len(x.m.queue) != 1 || x.m.queue[0].Title != "Four" {
		t.Fatalf("findadd: %v", x.m.queue)
	}
	x.ok(`add "https://example.com/a.mp3"`)
	if len(x.m.queue) != 2 || x.m.queue[1].URL != "https://example.com/a.mp3" {
		t.Fatalf("add: %v", x.m.queue)
	}
}
