package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Player drives a single headless mpv process over JSON IPC.
// mpv decodes/streams audio (and calls yt-dlp for YouTube/SoundCloud),
// our process only sends commands — this keeps RAM tiny.
type Player struct {
	cmd  *exec.Cmd
	conn io.ReadWriteCloser
	mu   sync.Mutex
	ev   func(any)
	load atomic.Int64 // number of the last Load (ties the playlist entries to it)
}

type evProp struct {
	Name string
	Data any
}
type evEnd struct{ Reason string }
type evStart struct{}

// evMedia: a media key (keyboard, headset, the Windows media overlay) → "next" | "prev" | "toggle" | "play" | "pause" | "stop"
type evMedia string

// evSkip: mpv itself left the track, because ⏭ (+1) or ⏮ (-1) was pressed in the
// system media overlay (see Load)
type evSkip int

// evLevel: loudness of the audio being played, for the beat-driven equalizer
type evLevel struct{ RMS, Peak float64 }

// media keys reach mpv as input keys (mpv owns the system media session);
// they come back to us as script messages
const mediaInputConf = `PLAYPAUSE script-message blankcloud toggle
PLAY script-message blankcloud play
PAUSE script-message blankcloud pause
STOP script-message blankcloud stop
NEXT script-message blankcloud next
PREV script-message blankcloud prev
FORWARD script-message blankcloud next
REWIND script-message blankcloud prev
`

const levelReq = 77 // request_id of the level polls
const metaReq = 78  // request_id of the tags of a local file

// The Windows media overlay (and the ⏭ ⏮ keys, which go through it) is driven by
// mpv, and mpv switches "next" / "previous" off while its playlist holds a single
// file; when they are on, it runs playlist-next / playlist-prev by itself. So the
// track sits between two placeholder entries: mpv stepping onto one of them means
// the button was pressed. The placeholders are never played.
var plSentinels = isWindows

const (
	loadReqBase  = 1000 // request_ids of Load: loadReqBase + 4·n + (0 track · 1 next · 2 prev)
	sentinelNext = "blankcloud-next"
	sentinelPrev = "blankcloud-prev"
)

// loadRef: which Load a playlist entry belongs to and what it is (0 track · 1 next · 2 prev)
type loadRef struct{ n, kind int }

func NewPlayer(cfg *Config, send func(any)) (*Player, error) {
	mpv := findBin("mpv", cfg.MpvPath)
	if mpv == "" {
		return nil, fmt.Errorf("%s", T("mpvMissing"))
	}
	sock := ipcPath()
	args := []string{
		"--idle=yes", "--no-video", "--no-terminal", "--really-quiet",
		"--input-ipc-server=" + sock,
		"--ytdl-format=bestaudio/best",
		"--cache=yes", "--demuxer-max-bytes=2MiB", "--demuxer-max-back-bytes=256KiB",
		"--demuxer-readahead-secs=20", "--vo=null", "--hwdec=no", "--no-config",
		"--audio-display=no", "--load-scripts=no", "--ytdl=yes", "--gapless-audio=no",
		fmt.Sprintf("--volume=%d", cfg.Volume), "--volume-max=200",
	}
	// every built-in Lua script = its own Lua VM + thread; keep only ytdl_hook.
	// Options differ between mpv versions, so add only the ones this mpv knows.
	args = append(args, supportedOpts(mpv, "osc=no", "load-stats-overlay=no", "load-console=no",
		"load-auto-profiles=no", "load-select=no", "load-positioning=no", "load-commands=no",
		"load-context-menu=no", "load-osd-console=no", "input-default-bindings=no",
		"player-operation-mode=cplayer")...) // mpv.exe started directly would switch to its GUI mode
	// extra mpv options, e.g. BLANKCLOUD_MPV_ARGS="--audio-device=pulse/xyz"
	args = append(args, strings.Fields(os.Getenv("BLANKCLOUD_MPV_ARGS"))...)
	inConf := filepath.Join(dataDir(), "mpv-input.conf")
	if os.WriteFile(inConf, []byte(mediaInputConf), 0o644) == nil {
		args = append(args, "--input-conf="+inConf)
	}
	if y := findBin("yt-dlp", ""); y != "" {
		args = append(args, "--script-opts=ytdl_hook-ytdl_path="+y)
	}
	cmd := exec.Command(mpv, args...)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	killWithParent(cmd)
	p := &Player{cmd: cmd, ev: send}
	var err error
	for i := 0; i < 50; i++ {
		if p.conn, err = dialIPC(sock); err == nil {
			break
		}
		time.Sleep(60 * time.Millisecond)
	}
	if err != nil {
		cmd.Process.Kill()
		return nil, fmt.Errorf("%s", Tf("mpvNoConn", err))
	}
	for i, prop := range []string{"time-pos", "duration", "pause", "volume", "media-title", "paused-for-cache"} {
		p.send("observe_property", i+1, prop)
	}
	// loudness meter for the equalizer; it doesn't change the sound
	p.send("af", "add", "@bcmeter:lavfi=[astats=metadata=1:reset=1:measure_perchannel=none:measure_overall=RMS_level+Peak_level]")
	p.SetEQ(cfg.EQOn, eqBands(cfg))
	p.SetNorm(cfg.Normalize)
	go p.readLoop()
	return p, nil
}

func supportedOpts(mpv string, opts ...string) []string {
	c := exec.Command(mpv, "--no-config", "--list-options")
	hideWindow(c)
	out, _ := c.Output()
	list := string(out)
	var res []string
	for _, o := range opts {
		name := o[:strings.IndexByte(o, '=')]
		if strings.Contains(list, " --"+name+" ") {
			res = append(res, "--"+o)
		}
	}
	return res
}

func (p *Player) send(args ...any) { p.sendReq(0, args...) }

// sendReq: a command whose answer comes back with this request_id (0 = no id)
func (p *Player) sendReq(id int, args ...any) {
	msg := map[string]any{"command": args}
	if id != 0 {
		msg["request_id"] = id
	}
	b, _ := json.Marshal(msg)
	b = append(b, '\n')
	p.mu.Lock()
	p.conn.Write(b)
	p.mu.Unlock()
}

func (p *Player) readLoop() {
	sc := bufio.NewScanner(p.conn)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	entries := map[int]loadRef{} // playlist_entry_id → what it is
	over := map[int]bool{}       // Loads whose placeholders no longer count
	for sc.Scan() {
		var m struct {
			Event  string   `json:"event"`
			Name   string   `json:"name"`
			Data   any      `json:"data"`
			Reason string   `json:"reason"`
			Args   []string `json:"args"`
			ReqID  int      `json:"request_id"`
			Entry  int      `json:"playlist_entry_id"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		if m.ReqID >= loadReqBase { // answer to a loadfile of Load: remember what the entry is
			if id, ok := dig(m.Data, "playlist_entry_id").(float64); ok {
				ref := loadRef{(m.ReqID - loadReqBase) / 4, (m.ReqID - loadReqBase) % 4}
				entries[int(id)] = ref
				for k, r := range entries { // entries of long gone tracks
					if r.n < ref.n-8 {
						delete(entries, k)
						delete(over, r.n)
					}
				}
			}
			continue
		}
		if ref, ok := entries[m.Entry]; ok && (m.Event == "start-file" || m.Event == "end-file") {
			switch {
			case ref.kind == 0 && m.Event == "end-file" && m.Reason != "stop":
				over[ref.n] = true // the track ended by itself: mpv moving on is not a button press
			case ref.kind != 0 && m.Event == "start-file" && !over[ref.n]:
				over[ref.n] = true
				p.send("stop") // drop the placeholders before mpv returns to the track
				p.ev(evSkip(3 - 2*ref.kind))
			}
			if ref.kind != 0 {
				continue // a placeholder failing to open is not a playback error
			}
		}
		if m.ReqID == levelReq {
			if d, ok := m.Data.(map[string]any); ok {
				p.ev(evLevel{metaDB(d, "lavfi.astats.Overall.RMS_level"), metaDB(d, "lavfi.astats.Overall.Peak_level")})
			}
			continue
		}
		if m.ReqID == metaReq {
			if d, ok := m.Data.(map[string]any); ok {
				tag := func(names ...string) string {
					for k, v := range d {
						for _, n := range names {
							if s, ok := v.(string); ok && strings.EqualFold(k, n) && strings.TrimSpace(s) != "" {
								return strings.TrimSpace(s)
							}
						}
					}
					return ""
				}
				p.ev(evMeta{tag("title"), tag("artist", "album_artist", "albumartist")})
			}
			continue
		}
		switch m.Event {
		case "client-message":
			if len(m.Args) == 2 && m.Args[0] == "blankcloud" {
				p.ev(evMedia(m.Args[1]))
			}
		case "property-change":
			p.ev(evProp{m.Name, m.Data})
		case "end-file":
			p.ev(evEnd{m.Reason})
		case "file-loaded":
			p.ev(evStart{})
		}
	}
}

func (p *Player) Load(url string) {
	p.send("set_property", "pause", false) // a new track always plays, even if the last one was paused
	if !plSentinels {
		p.send("loadfile", url, "replace")
		return
	}
	id := loadReqBase + 4*int(p.load.Add(1))
	p.sendReq(id, "loadfile", url, "replace")
	p.sendReq(id+1, "loadfile", sentinelNext, "append")
	p.sendReq(id+2, "loadfile", sentinelPrev, "append")
	p.send("playlist-move", 2, 0) // [prev, track, next], the track keeps playing
}

// SetTitle: the name the system media overlay shows (instead of the stream url)
func (p *Player) SetTitle(t string) { p.send("set_property", "force-media-title", t) }

// PollLevel asks for the current loudness; the answer arrives as evLevel
func (p *Player) PollLevel() {
	b := []byte(`{"command":["get_property","af-metadata/bcmeter"],"request_id":77}` + "\n")
	p.mu.Lock()
	p.conn.Write(b)
	p.mu.Unlock()
}

// metaDB reads a dB value of the astats metadata ("-inf" → -100)
func metaDB(d map[string]any, k string) float64 {
	s, _ := d[k].(string)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return -100
	}
	return v
}
func (p *Player) TogglePause()        { p.send("cycle", "pause") }
func (p *Player) Seek(sec float64)    { p.send("seek", sec, "relative") }
func (p *Player) SeekAbs(sec float64) { p.send("seek", sec, "absolute") }
func (p *Player) SetVolume(v int)     { p.send("set_property", "volume", v) }
func (p *Player) Stop()               { p.send("stop") }

func (p *Player) Close() {
	if p == nil {
		return
	}
	p.send("quit")
	done := make(chan struct{})
	go func() { p.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(700 * time.Millisecond):
		p.cmd.Process.Kill()
	}
	p.conn.Close()
	if !isWindows {
		os.Remove(ipcPath())
	}
}
