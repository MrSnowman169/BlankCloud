package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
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
}

type evProp struct {
	Name string
	Data any
}
type evEnd struct{ Reason string }
type evStart struct{}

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

func (p *Player) send(args ...any) {
	b, _ := json.Marshal(map[string]any{"command": args})
	b = append(b, '\n')
	p.mu.Lock()
	p.conn.Write(b)
	p.mu.Unlock()
}

func (p *Player) readLoop() {
	sc := bufio.NewScanner(p.conn)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var m struct {
			Event  string `json:"event"`
			Name   string `json:"name"`
			Data   any    `json:"data"`
			Reason string `json:"reason"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch m.Event {
		case "property-change":
			p.ev(evProp{m.Name, m.Data})
		case "end-file":
			p.ev(evEnd{m.Reason})
		case "file-loaded":
			p.ev(evStart{})
		}
	}
}

func (p *Player) Load(url string)     { p.send("loadfile", url, "replace") }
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
