package main

import (
	"strings"
	"time"
)

// Saving an opened album / playlist / artist page / search list to the library
// (♥ twice), and renaming your own playlists (double right click).

const dblWindow = 450 * time.Millisecond

var (
	lastLike   time.Time // the previous ♥ press
	lastRightP struct {  // the previous right click on a playlist
		v  int
		at time.Time
	}
	renaming *Playlist // the playlist the rename prompt edits
)

// likePressed: the ♥ key / button. A second press within dblWindow on an
// opened list also saves that list to your playlists.
func (m *model) likePressed() bool {
	now := time.Now()
	dbl := now.Sub(lastLike) < dblWindow
	lastLike = now
	if dbl {
		lastLike = time.Time{}                                // a third press starts over
		if pl := m.curList(); m.isSearch(pl) || m.isRec(pl) { // a recommendation list: a copy of it
			m.saveList(pl)
			return true
		}
	}
	return false
}

// savedName: "noize mc [YTM]" → "noize mc", "sadance · artist" → "sadance"
func savedName(pl *Playlist) string {
	n := pl.Name
	if i := strings.LastIndex(n, " ["); i > 0 && strings.HasSuffix(n, "]") {
		n = n[:i]
	}
	n = strings.TrimSuffix(n, " · "+T("kindArtist"))
	return strings.TrimSpace(n)
}

func (m *model) saveList(pl *Playlist) {
	name := savedName(pl)
	for _, p := range m.lib.Playlists {
		if p.Name == name {
			m.setStatus("· " + Tf("plExists", name))
			return
		}
	}
	np := &Playlist{Name: name, Origin: pl.Origin}
	for _, t := range pl.Tracks {
		if t.Kind == "" {
			np.Tracks = append(np.Tracks, t)
		}
	}
	if len(np.Tracks) == 0 {
		m.setStatus("· " + T("plNothing"))
		return
	}
	m.lib.Playlists = append(m.lib.Playlists, np)
	m.lib.Save()
	m.setStatus(okMsg(Tf("plSaved", name, len(np.Tracks))))
}

// rightOnPlaylist: a double right click on one of your playlists → rename prompt
func (m *model) rightOnPlaylist(v int) {
	now := time.Now()
	dbl := lastRightP.v == v && now.Sub(lastRightP.at) < dblWindow
	lastRightP.v, lastRightP.at = v, now
	if !dbl {
		return
	}
	lastRightP.at = time.Time{}
	idx := v
	if m.search != nil {
		idx--
	}
	if idx < 0 || idx >= len(m.lib.Playlists) {
		return
	}
	if idx == 0 {
		m.setStatus("· " + T("plNoRenameLiked"))
		return
	}
	renaming = m.lib.Playlists[idx]
	m.input, m.buf = inRename, renaming.Name
}

func (m *model) finishRename(name string) {
	if renaming == nil {
		return
	}
	old := renaming.Name
	renaming.Name = name
	renaming = nil
	m.lib.Save()
	m.setStatus(okMsg(Tf("plRenamed", old, name)))
}
