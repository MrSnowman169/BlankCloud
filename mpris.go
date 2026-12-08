package main

import (
	"math"
	"time"
)

// System media controls on Linux (MPRIS over D-Bus): the media keys of the
// keyboard / headset and the desktop's media widget talk to BlankCloud itself,
// because mpv has no MPRIS of its own. This file is the part every system
// compiles: what the player tells the desktop and what the desktop asks for.
// The D-Bus side is in mpris_linux.go; other systems get empty stubs.

// evSeekTo: the desktop asked for a position (absolute or relative, seconds)
type evSeekTo struct {
	sec float64
	rel bool
}

// evVolume: the desktop asked for a volume (0…200)
type evVolume int

// mprisState is everything the desktop shows about the player
type mprisState struct {
	status                    string // Playing | Paused | Stopped
	key                       string // track identity
	title, artist, cover, url string
	dur                       float64
	vol                       int
	shuffle                   bool
	loop                      string // None | Track | Playlist
	seekN                     int    // grows on every jump of the position
}

var (
	mprisCh    chan mprisState // nil = no media controls on this system
	mprisLast  mprisState
	mprisPosAt time.Time // when the position was last looked at…
	mprisPos   float64   // …and what it was
)

// syncMPRIS is called on every tick: it keeps the position fresh and sends
// the state only when something the desktop shows has changed.
func (m *model) syncMPRIS(now time.Time) {
	if mprisCh == nil {
		return
	}
	st := mprisState{status: "Stopped", vol: m.vol, shuffle: m.shuffle, loop: "None", seekN: mprisLast.seekN}
	switch m.repeat {
	case 1:
		st.loop = "Playlist"
	case 2:
		st.loop = "Track"
	}
	pos := 0.0
	if t := m.nowPlaying(); t != nil {
		st.status = "Playing"
		if m.paused {
			st.status = "Paused"
		}
		st.key, st.title, st.artist, st.cover, st.url = trackKey(*t), t.Title, t.Artist, t.Cover, t.URL
		st.dur = math.Max(0, m.dur)
		pos = math.Max(0, m.pos)
	}
	// a jump of the position inside one track (a seek) is announced to the desktop
	if st.key == mprisLast.key && st.key != "" && !mprisPosAt.IsZero() {
		want := mprisPos
		if mprisLast.status == "Playing" {
			want += now.Sub(mprisPosAt).Seconds()
		}
		if math.Abs(pos-want) > 2 {
			st.seekN++
		}
	}
	mprisPos, mprisPosAt = pos, now
	mprisSetPos(pos)
	if st == mprisLast {
		return
	}
	mprisLast = st
	select { // the latest state wins; the player never waits for D-Bus
	case <-mprisCh:
	default:
	}
	select {
	case mprisCh <- st:
	default:
	}
}
