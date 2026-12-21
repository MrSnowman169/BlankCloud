package main

import (
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// Karaoke mode (` key): the whole window becomes a stage — the cover turns
// into a spinning vinyl record on the left with the track controls under it,
// the lyrics on the right, the current line lit and kept in the middle.

type lyricsMsg struct {
	key string
	l   *lyrics
}

func (m *model) toggleKaraoke() {
	m.karaoke = !m.karaoke
	m.help, m.settings = false, false
	if m.karaoke {
		m.setStatus(okMsg(T("karaokeOn")))
	}
}

// lyricsCmd loads the lyrics of the playing track while the karaoke is open
func (m *model) lyricsCmd() tea.Cmd {
	np := m.nowPlaying()
	if (!m.karaoke && time.Since(m.linkLyr) > 30*time.Second) || np == nil {
		return nil
	}
	key := trackKey(*np)
	if _, ok := m.lyr[key]; ok {
		return nil
	}
	if len(m.lyr) > 16 {
		m.lyr = map[string]*lyrics{}
	}
	m.lyr[key] = nil // loading
	t, dur := *np, m.dur
	if t.Duration > 0 {
		dur = float64(t.Duration)
	}
	return func() tea.Msg {
		l, err := fetchLyrics(t, dur)
		if err != nil {
			l = &lyrics{} // no lyrics
		}
		return lyricsMsg{key, l}
	}
}

func (m *model) viewKaraoke(W, H int) string {
	// left: the record, as big as the height allows, the controls below
	vh := max(6, H-2-9)
	vw := vh * 2
	lw := min(vw+4, W*11/20)
	if vw > lw-4 {
		vw = (lw - 4) / 2 * 2
		vh = vw / 2
	}
	rw := W - lw
	iw := lw - 2
	const by = 2 // screen row of the box content

	pulse := 0.0
	if m.liveEQ() {
		pulse = math.Min(1, m.bt.kick*1.4)
	}
	rec := m.cover.RenderVinyl(m.angle, vw, vh, pulse)
	padL := max(0, (iw-vw)/2)
	lines := []string{""}
	for _, ln := range strings.Split(rec, "\n") {
		lines = append(lines, strings.Repeat(" ", padL)+ln)
	}
	m.addZone(1+padL, by+1, vw, vh, "btn", 0, "play") // click the record = pause / play
	t := m.nowPlaying()
	title, artist := T("silence"), ""
	if t != nil {
		title, artist = t.Title, t.Artist
	}
	center := func(s string, sw int) string { return strings.Repeat(" ", max(0, (iw-sw)/2)) + s }
	title, artist = trunc(title, iw-2), trunc(artist, iw-2)
	tw, aw := runewidth.StringWidth(title), runewidth.StringWidth(artist)
	if t != nil {
		m.addNowLink(1+max(0, (iw-tw)/2), by+len(lines)+1, title, "song")
		m.addNowLink(1+max(0, (iw-aw)/2), by+len(lines)+2, artist, "artist")
	}
	lines = append(lines, "",
		center(stA.Bold(true).Render(title), tw),
		center(stB.Render(artist), aw))

	// progress
	tpos, tdur := fmtDur(m.pos), fmtDur(m.dur)
	pw := max(5, iw-6-runewidth.StringWidth(tpos)-runewidth.StringWidth(tdur))
	frac := 0.0
	if m.dur > 0 {
		frac = math.Min(1, m.pos/m.dur)
	}
	fill := int(frac * float64(pw))
	var pb lineB
	pb.add(" " + stText.Render(tpos) + " ")
	bx0 := pb.add(grad(strings.Repeat(G.Fill, fill), th.C, th.A) + stB.Render(G.Knob) + stDeep(strings.Repeat(G.Empty, max(0, pw-fill))))
	pb.add(" " + stDim.Render(tdur))
	m.addZone(1+bx0, by+len(lines), pw+1, 1, "seek", 0, "")
	lines = append(lines, pb.sb.String())

	// beat equalizer, centered
	eqTop, eqBot := m.viewEQ(iw - 4)
	ew := lipgloss.Width(eqBot)
	if eqTop != "" {
		lines = append(lines, center(eqTop, ew))
	}
	lines = append(lines, center(eqBot, ew))

	// controls
	pp := G.Play
	if m.playing && !m.paused {
		pp = G.Pause
	}
	var cb lineB
	y := by + len(lines)
	btns := []struct {
		label, act string
		on         bool
	}{{G.Prev, "prev", false}, {pp, "play", m.playing && !m.paused}, {G.Next, "next", false}, {"♥", "like", false},
		{[]string{G.Rep + " OFF", G.Rep + " ALL", G.Rep + " ONE", G.Wave + " SIM"}[m.repeat], "repeat", m.repeat > 0}}
	var parts []string
	total := 0
	for _, b := range btns {
		st := stBtn
		if b.on {
			st = stBtnOn
		}
		s := st.Render(" " + b.label + " ")
		parts = append(parts, s)
		total += lipgloss.Width(s) + 1
	}
	x0 := max(0, (iw-total)/2)
	cb.add(strings.Repeat(" ", x0))
	for i, s := range parts {
		x := cb.add(s)
		m.addZone(1+x, y, lipgloss.Width(s), 1, "btn", 0, btns[i].act)
		cb.add(" ")
	}
	lines = append(lines, cb.sb.String())
	left := box("KARAOKE", lines, lw, H, false)

	// right: lyrics
	title2, ll := m.lyricsPanel(rw-2, H-2)
	right := box(title2, ll, rw, H, true)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

// lyricsPanel: the lyrics of the playing track for an area w × rows cells, the
// line being sung big and kept in the middle (or a note: nothing plays, loading,
// no lyrics); title is the caption of the panel.
func (m *model) lyricsPanel(w, rows int) (title string, ll []string) {
	t := m.nowPlaying()
	var l *lyrics
	if t != nil {
		l = m.lyr[trackKey(*t)]
	}
	switch {
	case t == nil:
		ll = m.lyricNote(rows, w, T("karaokeIdle"))
	case l == nil:
		ll = m.lyricNote(rows, w, spinner()+" "+T("lyricsLoading"))
	case len(l.lines) == 0:
		ll = m.lyricNote(rows, w, T("lyricsNone"))
	default:
		ll = m.viewLyrics(l, w, rows)
	}
	title = "LYRICS · ↑↓ " + T("lyrSizeHint")
	if l != nil && len(l.lines) > 0 && !l.synced {
		title = "LYRICS · " + T("lyricsPlain") + " · ↑↓ " + T("lyrSizeHint")
	}
	return title, ll
}

func (m *model) lyricNote(rows, w int, s string) []string {
	c := newCanvas(w, rows)
	c.text((w-runewidth.StringWidth(s))/2, rows/2, s, mustHex(th.Dim), false)
	hint := Tf("karaokeHint", keyLabel(bindings["karaoke"]))
	c.text((w-runewidth.StringWidth(hint))/2, rows/2+2, hint, mustHex(th.Deep), false)
	c.stars(starTime())
	return c.lines()
}

// starTime: the clock the corner stars twinkle by; in the Static style they stand still
func starTime() time.Time {
	if stillOn {
		return time.UnixMilli(0)
	}
	return time.Now()
}
