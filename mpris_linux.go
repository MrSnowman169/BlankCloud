//go:build linux

package main

import (
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

// MPRIS: BlankCloud appears on the session bus as org.mpris.MediaPlayer2.blankcloud,
// so the desktop's media keys (⏯ ⏭ ⏮), its media widget and tools like playerctl
// control it and show the track. Everything the desktop asks for comes back to
// the interface as a message, the same way mpv's events do.

const (
	mprisObj    = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	mprisRoot   = "org.mpris.MediaPlayer2"
	mprisPlayer = "org.mpris.MediaPlayer2.Player"
	mprisName   = "org.mpris.MediaPlayer2.blankcloud"
)

var (
	mprisMu    sync.Mutex
	mprisConn  *dbus.Conn
	mprisProps *prop.Properties
	mprisDone  chan struct{}
)

// mprisRootAPI: org.mpris.MediaPlayer2 (a terminal program can't be raised or quit from outside)
type mprisRootAPI struct{}

func (mprisRootAPI) Raise() *dbus.Error { return nil }
func (mprisRootAPI) Quit() *dbus.Error  { return nil }

// mprisPlayerAPI: org.mpris.MediaPlayer2.Player
type mprisPlayerAPI struct{ send func(any) }

func (a mprisPlayerAPI) Next() *dbus.Error      { a.send(evMedia("next")); return nil }
func (a mprisPlayerAPI) Previous() *dbus.Error  { a.send(evMedia("prev")); return nil }
func (a mprisPlayerAPI) Pause() *dbus.Error     { a.send(evMedia("pause")); return nil }
func (a mprisPlayerAPI) PlayPause() *dbus.Error { a.send(evMedia("toggle")); return nil }
func (a mprisPlayerAPI) Stop() *dbus.Error      { a.send(evMedia("stop")); return nil }
func (a mprisPlayerAPI) Play() *dbus.Error      { a.send(evMedia("play")); return nil }

// SeekBy is MPRIS "Seek": relative, microseconds (exported under that name;
// a Go method called Seek is expected to be io.Seeker's)
func (a mprisPlayerAPI) SeekBy(us int64) *dbus.Error {
	a.send(evSeekTo{float64(us) / 1e6, true})
	return nil
}

// SetPosition: absolute, microseconds
func (a mprisPlayerAPI) SetPosition(_ dbus.ObjectPath, us int64) *dbus.Error {
	a.send(evSeekTo{float64(us) / 1e6, false})
	return nil
}

func (mprisPlayerAPI) OpenUri(string) *dbus.Error { return nil }

// startMPRIS puts the player on the session bus. Without a bus (a bare console,
// ssh) it does nothing and the player works as before.
func startMPRIS(send func(any)) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	ro := func(v any) *prop.Prop { return &prop.Prop{Value: v, Emit: prop.EmitTrue} }
	props, err := prop.Export(conn, mprisObj, prop.Map{
		mprisRoot: {
			"CanQuit":             ro(false),
			"CanRaise":            ro(false),
			"HasTrackList":        ro(false),
			"Identity":            ro(AppName),
			"SupportedUriSchemes": ro([]string{}),
			"SupportedMimeTypes":  ro([]string{}),
		},
		mprisPlayer: {
			"PlaybackStatus": ro("Stopped"),
			"LoopStatus":     ro("None"),
			"Rate":           ro(1.0),
			"Shuffle":        ro(false),
			"Metadata":       ro(map[string]dbus.Variant{}),
			"Volume": {Value: 1.0, Writable: true, Emit: prop.EmitTrue, Callback: func(c *prop.Change) *dbus.Error {
				if v, ok := c.Value.(float64); ok {
					send(evVolume(int(v*100 + 0.5)))
				}
				return nil
			}},
			"Position":      {Value: int64(0), Emit: prop.EmitFalse},
			"MinimumRate":   ro(1.0),
			"MaximumRate":   ro(1.0),
			"CanGoNext":     ro(true),
			"CanGoPrevious": ro(true),
			"CanPlay":       ro(true),
			"CanPause":      ro(true),
			"CanSeek":       ro(true),
			"CanControl":    ro(true),
		},
	})
	if err != nil {
		conn.Close()
		return
	}
	root, player := mprisRootAPI{}, mprisPlayerAPI{send}
	conn.Export(root, mprisObj, mprisRoot)
	conn.ExportWithMap(player, map[string]string{"SeekBy": "Seek"}, mprisObj, mprisPlayer)
	playerMethods := introspect.Methods(player)
	for i := range playerMethods {
		if playerMethods[i].Name == "SeekBy" {
			playerMethods[i].Name = "Seek"
		}
	}
	conn.Export(introspect.NewIntrospectable(&introspect.Node{
		Name: string(mprisObj),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: mprisRoot, Methods: introspect.Methods(root), Properties: props.Introspection(mprisRoot)},
			{Name: mprisPlayer, Methods: playerMethods, Properties: props.Introspection(mprisPlayer),
				Signals: []introspect.Signal{{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x", Direction: "out"}}}}},
		},
	}), mprisObj, "org.freedesktop.DBus.Introspectable")

	// a second BlankCloud window gets its own name, as the MPRIS spec asks
	name := mprisName
	if r, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		name += ".instance" + strconv.Itoa(os.Getpid())
		if r, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
			conn.Close()
			return
		}
	}

	ch, done := make(chan mprisState, 1), make(chan struct{})
	mprisMu.Lock()
	mprisConn, mprisProps, mprisDone = conn, props, done
	mprisMu.Unlock()
	mprisCh = ch
	go func() {
		defer close(done)
		var last mprisState
		for st := range ch {
			mprisApply(conn, props, last, st)
			last = st
		}
	}()
}

// mprisApply sends what changed between two states
func mprisApply(conn *dbus.Conn, props *prop.Properties, old, st mprisState) {
	set := func(name string, v any) { props.SetMust(mprisPlayer, name, v) }
	if st.key != old.key || st.title != old.title || st.artist != old.artist || st.cover != old.cover || st.dur != old.dur {
		md := map[string]dbus.Variant{}
		if st.key != "" {
			md["mpris:trackid"] = dbus.MakeVariant(dbus.ObjectPath("/org/blankcloud/track/" + strconv.FormatInt(time.Now().UnixNano(), 10)))
			md["xesam:title"] = dbus.MakeVariant(st.title)
			if st.artist != "" {
				md["xesam:artist"] = dbus.MakeVariant([]string{st.artist})
			}
			if st.cover != "" {
				md["mpris:artUrl"] = dbus.MakeVariant(st.cover)
			}
			if st.url != "" {
				md["xesam:url"] = dbus.MakeVariant(st.url)
			}
			if st.dur > 0 {
				md["mpris:length"] = dbus.MakeVariant(int64(st.dur * 1e6))
			}
		}
		set("Metadata", md)
	}
	if st.status != old.status {
		set("PlaybackStatus", st.status)
	}
	if st.loop != old.loop {
		set("LoopStatus", st.loop)
	}
	if st.shuffle != old.shuffle {
		set("Shuffle", st.shuffle)
	}
	if st.vol != old.vol {
		set("Volume", float64(st.vol)/100)
	}
	if st.seekN != old.seekN {
		if v, err := props.Get(mprisPlayer, "Position"); err == nil {
			conn.Emit(mprisObj, mprisPlayer+".Seeked", v.Value())
		}
	}
}

// mprisSetPos keeps the Position property current (it is only read, never announced)
func mprisSetPos(sec float64) {
	mprisMu.Lock()
	p := mprisProps
	mprisMu.Unlock()
	if p != nil {
		p.SetMust(mprisPlayer, "Position", int64(sec*1e6))
	}
}

// stopMPRIS takes the player off the bus
func stopMPRIS() {
	mprisMu.Lock()
	conn, done := mprisConn, mprisDone
	mprisConn, mprisProps = nil, nil
	mprisMu.Unlock()
	if conn == nil {
		return
	}
	close(mprisCh)
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
	}
	conn.Close()
}
