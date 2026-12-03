package main

import (
	crand "crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"
)

// Discord Rich Presence: "Listening to BlankCloud" with the cover, the title and
// the elapsed time. It talks to the Discord desktop app over its local IPC
// socket, in a background goroutine, so the player never waits for it.
// Off by default (Settings → Discord). The app name shown by Discord is the
// name of the application in the Discord Developer Portal.

// discordClientID is the Application ID of the "BlankCloud" app in the Discord
// Developer Portal. Empty = the feature is hidden and inactive.
var discordClientID = "1578091047769084014"

// discordProjectURL is the button under the status (Discord shows buttons to other people only).
const discordProjectURL = "https://github.com/MrSnowman169/BlankCloud"

// discordPhrases is how many random lines there are (strings dc.ph0 … dc.ph9)
const discordPhrases = 10

// discordLogoKey is an image asset uploaded to that app; used when a track has no cover URL.
const discordLogoKey = "logo"

var discordDial = dialDiscord // var: tests replace it with an in-memory pipe

type presence struct {
	title, artist, cover string
	start                int64 // unix ms when the track started (elapsed timer); 0 = no timer
	paused               bool
	phrase               string // random line for this track (shown as the cover tooltip)
	key                  string // track identity, for "did anything change"
}

var (
	presenceCh   = make(chan *presence, 1) // latest state wins; nil = clear the status
	presenceQuit = make(chan struct{})     // closed on exit: clear and disconnect
	presenceDone = make(chan struct{})
	presenceLast *presence // what the UI last pushed (nil = nothing shown)
)

// startPresence starts the sender goroutine. It does nothing without a client ID.
func startPresence() {
	if discordClientID == "" {
		close(presenceDone)
		return
	}
	go func() {
		defer close(presenceDone)
		var c *discordConn
		for {
			select {
			case p := <-presenceCh:
				if p == nil {
					if c != nil {
						c.clear()
					}
					continue
				}
				if c == nil {
					conn, err := connectDiscord(discordClientID)
					if err != nil {
						continue // Discord isn't running: try again on the next change
					}
					c = conn
				}
				if err := c.setActivity(p); err != nil {
					c.Close()
					c = nil
				}
			case <-presenceQuit:
				if c != nil {
					c.clear()
					c.Close()
				}
				return
			}
		}
	}()
}

// stopPresence clears the status and waits a moment for the sender to finish.
func stopPresence() {
	if discordClientID == "" {
		return
	}
	close(presenceQuit)
	select {
	case <-presenceDone:
	case <-time.After(1500 * time.Millisecond):
	}
}

// pushPresence replaces whatever is waiting to be sent (never blocks the UI).
func pushPresence(p *presence) {
	select {
	case <-presenceCh:
	default:
	}
	select {
	case presenceCh <- p:
	default:
	}
}

// syncPresence is called on every tick: it sends a change only when the track,
// the pause state or the playback position (after a seek) changed.
func (m *model) syncPresence() {
	if discordClientID == "" {
		return
	}
	var want *presence
	if !m.cfg.DiscordOff && m.playing && m.qIdx >= 0 && m.qIdx < len(m.queue) {
		t := m.queue[m.qIdx]
		want = &presence{title: t.Title, artist: t.Artist, cover: t.Cover, paused: m.paused,
			key: t.Display() + "|" + t.Cover}
		if !m.paused {
			want.start = time.Now().UnixMilli() - int64(m.pos*1000)
		}
		if !m.cfg.DiscordNoPhrases {
			if last := presenceLast; last != nil && last.key == want.key {
				want.phrase = last.phrase // same track: keep its line
			} else {
				want.phrase = T("dc.ph" + strconv.Itoa(rand.Intn(discordPhrases)))
			}
		}
	}
	if want == nil {
		if presenceLast != nil {
			presenceLast = nil
			pushPresence(nil)
		}
		return
	}
	if last := presenceLast; last != nil && last.key == want.key && last.paused == want.paused {
		drift := want.start - last.start
		if want.paused || (drift < 5000 && drift > -5000) {
			return // nothing new to show
		}
	}
	presenceLast = want
	pushPresence(want)
}

// activity is the SET_ACTIVITY payload for a track
func (p *presence) activity() map[string]any {
	img := discordLogoKey
	if strings.HasPrefix(p.cover, "https://") {
		img = p.cover
	}
	tip := "BlankCloud"
	if p.phrase != "" {
		tip = p.phrase
	}
	a := map[string]any{
		"type":    2, // "Listening to …"
		"details": clip(p.title, 128),
		"assets": map[string]string{
			"large_image": img,
			"large_text":  clip(tip, 128),
		},
	}
	if len([]rune(p.title)) < 2 { // Discord needs at least two characters
		a["details"] = p.title + " "
	}
	state := p.artist
	if p.paused {
		state = "⏸ " + state
	} else if p.start > 0 {
		a["timestamps"] = map[string]int64{"start": p.start}
	}
	if state != "" {
		a["state"] = clip(state, 128)
	}
	a["buttons"] = []map[string]string{{"label": "BlankCloud", "url": discordProjectURL}}
	return a
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// ---------- IPC protocol: 8-byte header (opcode, length; little endian) + JSON ----------

type discordConn struct {
	rw io.ReadWriteCloser
}

func connectDiscord(id string) (*discordConn, error) {
	var lastErr error
	for i := 0; i < 10; i++ {
		rw, err := discordDial(i)
		if err != nil {
			lastErr = err
			continue
		}
		c := &discordConn{rw: rw}
		if err := c.write(0, map[string]any{"v": 1, "client_id": id}); err != nil {
			c.Close()
			return nil, err
		}
		if _, _, err := readDiscordFrame(rw); err != nil { // READY
			c.Close()
			return nil, err
		}
		return c, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no discord-ipc socket")
	}
	return nil, lastErr
}

func (c *discordConn) Close() { c.rw.Close() }

func (c *discordConn) write(op uint32, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	frame := make([]byte, 8, 8+len(body))
	binary.LittleEndian.PutUint32(frame[0:4], op)
	binary.LittleEndian.PutUint32(frame[4:8], uint32(len(body)))
	_, err = c.rw.Write(append(frame, body...))
	return err
}

// call sends one command and reads Discord's answer. Reading in the same goroutine
// matters: on Windows a pending read blocks writes on the same pipe handle.
func (c *discordConn) call(v any) error {
	if err := c.write(1, v); err != nil {
		return err
	}
	_, _, err := readDiscordFrame(c.rw)
	return err
}

func (c *discordConn) setActivity(p *presence) error {
	return c.call(map[string]any{
		"cmd":   "SET_ACTIVITY",
		"nonce": nonce(),
		"args": map[string]any{
			"pid":      os.Getpid(),
			"activity": p.activity(),
		},
	})
}

func (c *discordConn) clear() {
	c.call(map[string]any{"cmd": "SET_ACTIVITY", "nonce": nonce(),
		"args": map[string]any{"pid": os.Getpid(), "activity": nil}})
}

func nonce() string {
	b := make([]byte, 8)
	crand.Read(b)
	return hex.EncodeToString(b)
}

func readDiscordFrame(r io.Reader) (uint32, []byte, error) {
	hdr := make([]byte, 8)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return 0, nil, err
	}
	op := binary.LittleEndian.Uint32(hdr[0:4])
	n := binary.LittleEndian.Uint32(hdr[4:8])
	if n > 1<<20 {
		return 0, nil, fmt.Errorf("discord frame too large")
	}
	body := make([]byte, n)
	_, err := io.ReadFull(r, body)
	return op, body, err
}
