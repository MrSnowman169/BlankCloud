package main

import (
	"math/rand"

	"github.com/charmbracelet/lipgloss"

	tea "github.com/charmbracelet/bubbletea"
)

// Editing your playlists with the mouse (2.20):
//   - drag a track up or down its playlist to reorder it;
//   - drop it on the name of another playlist to move it there (a track dragged out of
//     a search list, an album or an artist page is added instead: those lists are not yours);
//   - middle click a track to delete it (with the usual question);
//   - the right-click picker can also delete the track and move it instead of copying.

type dragState struct {
	pl    *Playlist
	cur   int  // where the dragged track is now
	moved bool // the order changed: save it on drop
	own   bool // pl is one of your playlists: it may be reordered
	over  int  // the playlist row (index in m.lists()) under the pointer, -1 none
}

// ownIndex: the place of p among your playlists, -1 for a search list / album / artist page
func (m *model) ownIndex(p *Playlist) int {
	for i, x := range m.lib.Playlists {
		if x == p {
			return i
		}
	}
	return -1
}

// startDrag: the left button went down on track i of the shown list
func (m *model) startDrag(i int) {
	pl := m.curList()
	if pl == nil || i < 0 || i >= len(pl.Tracks) || pl.Tracks[i].Kind != "" {
		return
	}
	m.drag = &dragState{pl: pl, cur: i, own: m.ownIndex(pl) >= 0, over: -1}
}

// dropTarget: your playlist at row v of the playlist list (nil for anything else)
func (m *model) dropTarget(v int) *Playlist {
	ls := m.lists()
	if v < 0 || v >= len(ls) || m.ownIndex(ls[v]) < 0 {
		return nil
	}
	return ls[v]
}

// moveItem moves ts[from] to ts[to], shifting the tracks in between
func moveItem(ts []Track, from, to int) {
	if from == to || from < 0 || to < 0 || from >= len(ts) || to >= len(ts) {
		return
	}
	t := ts[from]
	if from < to {
		copy(ts[from:to], ts[from+1:to+1])
	} else {
		copy(ts[to+1:from+1], ts[to:from])
	}
	ts[to] = t
}

// dragMouse: the pointer moved with the button down, or the button went up
func (m *model) dragMouse(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	d := m.drag
	if e.Action == tea.MouseActionRelease {
		m.drag = nil
		m.drop(d, e)
		return m, nil
	}
	d.over = -1
	z, ok := m.hit(e.X, e.Y)
	if !ok {
		return m, nil
	}
	switch z.id {
	case "tr":
		pl := m.curList()
		if !d.own || pl != d.pl || z.v == d.cur || z.v >= len(pl.Tracks) || pl.Tracks[z.v].Kind != "" {
			break
		}
		moveItem(pl.Tracks, d.cur, z.v)
		d.cur, d.moved, m.trCur = z.v, true, z.v
		m.setStatus("↕ " + Tf("dragOrder", sanitize(pl.Tracks[z.v].Display())))
	case "pl":
		if t := m.dropTarget(z.v); t != nil && t != d.pl {
			d.over = z.v
			key := "dragMoveTo"
			if !d.own {
				key = "dragAddTo"
			}
			m.setStatus("→ " + Tf(key, sanitize(t.Name)))
		}
	}
	return m, nil
}

// drop: the button went up; on a playlist name the track moves (or is added) there
func (m *model) drop(d *dragState, e tea.MouseMsg) {
	if d == nil || d.cur >= len(d.pl.Tracks) {
		return
	}
	if d.moved {
		m.lib.Save()
		m.setStatus(okMsg(T("dragSaved")))
	}
	z, ok := m.hit(e.X, e.Y)
	if !ok || z.id != "pl" {
		return
	}
	t := m.dropTarget(z.v)
	if t == nil || t == d.pl {
		return
	}
	if d.own {
		m.moveTrackTo(d.pl, d.cur, t)
	} else {
		m.addTo(t, d.pl.Tracks[d.cur])
	}
}

// moveTrackTo moves track i of your playlist src to the end of dst
func (m *model) moveTrackTo(src *Playlist, i int, dst *Playlist) {
	if src == nil || dst == nil || src == dst || i < 0 || i >= len(src.Tracks) {
		return
	}
	t := src.Tracks[i]
	for _, x := range dst.Tracks {
		if trackKey(x) == trackKey(t) {
			m.setStatus("· " + Tf("alreadyIn", dst.Name))
			return
		}
	}
	dst.Tracks = append(dst.Tracks, t)
	src.Tracks = append(src.Tracks[:i], src.Tracks[i+1:]...)
	m.lib.Save()
	m.move(0)
	m.setStatus(okMsg(Tf("movedTo", sanitize(t.Display()), dst.Name)))
}

// ---------- the right-click picker ----------

// pickAct: a button above the playlists of the picker
type pickAct struct {
	label, id string
	on        bool
}

// pickActs: what the picker offers besides adding — only for a track of your own playlist
func (m *model) pickActs() []pickAct {
	pl := m.curList()
	if pl == nil || m.ownIndex(pl) < 0 || m.selTrack() == nil {
		return nil
	}
	mode := T("pickCopy")
	if m.pickMove {
		mode = T("pickMove")
	}
	return []pickAct{
		{"⇢ " + mode, "move", m.pickMove},
		{"✕ " + T("pickDel"), "del", false},
		{"⇄ " + T("pickShuffle"), "shufflePl", false},
	}
}

// pickActLine draws the buttons as one line starting at screen (x, y) and registers them
func (m *model) pickActLine(x, y int) string {
	var b lineB
	for _, a := range m.pickActs() {
		st := stBtn
		if a.on {
			st = stBtnOn
		}
		s := st.Render(" " + a.label + " ")
		bx := b.add(s)
		m.addZone(x+bx, y, lipgloss.Width(s), 1, "pickAct", 0, a.id)
		b.add(" ")
	}
	return b.sb.String()
}

// pickDo: a picker button was clicked (or its key pressed)
func (m *model) pickDo(id string) {
	switch id {
	case "move":
		m.pickMove = !m.pickMove
	case "del":
		m.input = inNone
		m.askDelete()
	case "shufflePl":
		m.input = inNone
		m.askShuffle()
	}
}

// pickChosen: a playlist of the picker was chosen — add the track, or move it there
func (m *model) pickChosen(i int) {
	m.input = inNone
	if i < 0 || i >= len(m.lib.Playlists) {
		return
	}
	t := m.selTrack()
	if t == nil {
		return
	}
	if pl := m.curList(); m.pickMove && m.ownIndex(pl) >= 0 {
		m.moveTrackTo(pl, m.trCur, m.lib.Playlists[i])
		return
	}
	m.addTo(m.lib.Playlists[i], *t)
}

// askShuffle: the "shuffle the playlist" command (M, or the picker's button). Unlike the
// shuffle mode it changes the order saved in the playlist itself, so it asks first.
func (m *model) askShuffle() {
	pl := m.curList()
	if pl == nil || m.ownIndex(pl) < 0 {
		m.setStatus("· " + T("shufOwnOnly"))
		return
	}
	if len(pl.Tracks) < 2 {
		m.setStatus("· " + T("shufTooShort"))
		return
	}
	m.input, m.buf = inConfirm, Tf("shufAsk", sanitize(pl.Name), len(pl.Tracks))
	m.confirm = func() {
		shuffleTracks(pl.Tracks, rand.Intn)
		m.lib.Save()
		m.trCur, m.trOff = 0, 0
		m.move(0)
		m.setStatus(okMsg(Tf("shufDone", pl.Name)))
	}
}

// shuffleTracks: Fisher–Yates with the given source of randomness (tests pass their own).
// A list of two or more never comes back in the same order.
func shuffleTracks(ts []Track, intn func(int) int) {
	if len(ts) < 2 {
		return
	}
	before := make([]string, len(ts))
	for i, t := range ts {
		before[i] = trackKey(t)
	}
	for try := 0; try < 8; try++ {
		for i := len(ts) - 1; i > 0; i-- {
			j := intn(i + 1)
			ts[i], ts[j] = ts[j], ts[i]
		}
		for i, t := range ts {
			if trackKey(t) != before[i] {
				return
			}
		}
	}
	ts[0], ts[1] = ts[1], ts[0] // the dice kept the order eight times: at least swap two
}

// openPicker: the right click / the "add" key on a track
func (m *model) openPicker() {
	m.input, m.pickCur, m.pickMove = inAddTo, 0, false
}
