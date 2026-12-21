package main

// Style "cyber" — "Cyberpunk HUD": the heads-up display of a netrunner's deck.
// No closed boxes: corner brackets, cut corners, tags, hex addresses and dotted
// leaders. The playlists are a channel strip of tabs on top, the tracks a tall
// data stream with line addresses on the left, the right side is the hologram:
// the cover with scan lines and a sweeping beam, telemetry readouts, a vertical
// spectrum along the right edge, a segmented charge bar and a ticker line.
// The karaoke screen "decrypts" the lyrics out of scrambled characters.
//
// The whole screen is a grid of cells (cyberScr) drawn at absolute positions;
// the ready-made panels (tracks, settings, help, footer) are ANSI strings laid
// over it. Glitches only ever recolor cells or swap characters in decorative
// places, so click targets never move.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

var (
	cyberYellow = [3]float64{252, 238, 10} // signature: acid yellow
	cyberPink   = [3]float64{255, 0, 110}  // signature: hot magenta
	cyberBg     = [3]float64{11, 14, 20}
	cyberWhite  = [3]float64{255, 255, 255}
	cyberEpoch  = time.Now().Add(-time.Second)
)

const cyberNoise = "0123456789ABCDEF#$%&*+=<>/?!@"

// ---------------- the cell screen ----------------

type cyberCell struct {
	r      rune // 0 = blank
	fg, bg [3]float64
	hasBg  bool
	bold   bool
	strike bool
	cont   bool // right half of a wide rune
}

type cyberBlit struct {
	x, w int
	s    string
}

type cyberScr struct {
	w, h  int
	cells []cyberCell
	blits map[int][]cyberBlit
}

func cyberNewScr(w, h int) *cyberScr {
	return &cyberScr{w: w, h: h, cells: make([]cyberCell, w*h), blits: map[int][]cyberBlit{}}
}

func (s *cyberScr) at(x, y int) *cyberCell {
	if x < 0 || y < 0 || x >= s.w || y >= s.h {
		return nil
	}
	return &s.cells[y*s.w+x]
}

func (s *cyberScr) set(x, y int, r rune, fg [3]float64) {
	if cl := s.at(x, y); cl != nil {
		*cl = cyberCell{r: r, fg: fg}
	}
}

// putc writes str at x, y with the cell attributes of proto; returns the x after it
func (s *cyberScr) putc(x, y int, str string, proto cyberCell) int {
	for _, r := range str {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x >= 0 && x+rw <= s.w && y >= 0 && y < s.h {
			cl := proto
			cl.r = r
			s.cells[y*s.w+x] = cl
			if rw == 2 {
				s.cells[y*s.w+x+1] = cyberCell{cont: true}
			}
		}
		x += rw
	}
	return x
}

func (s *cyberScr) put(x, y int, str string, fg [3]float64, bold bool) int {
	return s.putc(x, y, str, cyberCell{fg: fg, bold: bold})
}

func (s *cyberScr) putBg(x, y int, str string, fg, bg [3]float64, bold bool) int {
	return s.putc(x, y, str, cyberCell{fg: fg, bg: bg, hasBg: true, bold: bold})
}

// grad writes str with a color running from a to b
func (s *cyberScr) grad(x, y int, str string, a, b [3]float64, bold bool) int {
	n := max(1, runewidth.StringWidth(str)-1)
	x0 := x
	for _, r := range str {
		x = s.put(x, y, string(r), lerp3(a, b, float64(x-x0)/float64(n)), bold)
	}
	return x
}

// fill repeats the glyph g over n cells
func (s *cyberScr) fill(x, y, n int, g string, fg [3]float64) {
	for i := 0; i < n; i++ {
		s.put(x+i, y, g, fg, false)
	}
}

// blit lays a ready ANSI string over the cells of row y from column x, w cells wide
func (s *cyberScr) blit(x, y, w int, str string) {
	if y < 0 || y >= s.h || w <= 0 || x < 0 || x+w > s.w {
		return
	}
	s.blits[y] = append(s.blits[y], cyberBlit{x, w, str})
}

func (s *cyberScr) String() string {
	var sb strings.Builder
	sb.Grow(s.w * s.h * 8)
	for y := 0; y < s.h; y++ {
		bl := s.blits[y]
		sort.Slice(bl, func(i, j int) bool { return bl[i].x < bl[j].x })
		bi := 0
		last := ""
		for x := 0; x < s.w; {
			for bi < len(bl) && bl[bi].x < x {
				bi++
			}
			if bi < len(bl) && bl[bi].x == x {
				sb.WriteString("\x1b[0m" + pad(bl[bi].s, bl[bi].w) + "\x1b[0m")
				x += bl[bi].w
				bi++
				last = "\x1b[0m"
				continue
			}
			cl := s.cells[y*s.w+x]
			x++
			if cl.cont {
				continue
			}
			code := "\x1b[0m"
			r := cl.r
			if r == 0 {
				r = ' '
			}
			if r != ' ' || cl.hasBg {
				code = "\x1b[0;38;2;" + rgbNums(cl.fg)
				if cl.hasBg {
					code += ";48;2;" + rgbNums(cl.bg)
				}
				if cl.bold {
					code += ";1"
				}
				if cl.strike {
					code += ";9"
				}
				code += "m"
			}
			if code != last {
				sb.WriteString(code)
				last = code
			}
			sb.WriteRune(r)
		}
		sb.WriteString("\x1b[0m")
		if y < s.h-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// ---------------- glyphs ----------------

type cyberGlyphs struct {
	tl, tr, bl, br     string // heavy corner brackets
	ctl, ctr, cbl, cbr string // target brackets of the hologram
	cutL, cutR         string // cut corners of a tab
	logo               string
	dash, hv           string // dotted leader, heavy stub
	vdot, thumb        string // scroll track and its thumb
	segOn, segOff      string // charge bar
	volOn, volOff      string
	moreL, moreR       string
	up                 string
	noise              []rune
	half               rune // spectrum: half a cell of a bar
}

func cyberGl() cyberGlyphs {
	if legacyConsole {
		return cyberGlyphs{tl: "┌", tr: "┐", bl: "└", br: "┘", ctl: "┌", ctr: "┐", cbl: "└", cbr: "┘",
			cutL: "▐", cutR: "▌", logo: "▄▀", dash: "·", hv: "═", vdot: "│", thumb: "█",
			segOn: "■", segOff: "·", volOn: "█", volOff: "░", moreL: "◄", moreR: "►", up: "▲",
			noise: []rune("░▒▓▒"), half: '▄'}
	}
	return cyberGlyphs{tl: "┏", tr: "┓", bl: "┗", br: "┛", ctl: "⌜", ctr: "⌝", cbl: "⌞", cbr: "⌟",
		cutL: "◢", cutR: "◣", logo: "◢◤", dash: "┄", hv: "━", vdot: "┆", thumb: "┃",
		segOn: "▰", segOff: "▱", volOn: "▮", volOff: "▯", moreL: "‹", moreR: "›", up: "▲",
		noise: []rune("▚▞░▒▓▞"), half: '▗'}
}

// ---------------- small helpers ----------------

func cyberHash(a, b, c int) uint32 {
	h := uint32(a)*0x9E3779B1 ^ uint32(b)*0x85EBCA77 ^ uint32(c)*0xC2B2AE3D
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h *= 0x297A2D39
	h ^= h >> 15
	return h
}

func cyberRnd(a, b, c int) float64 { return float64(cyberHash(a, b, c)%10007) / 10007 }

func cyberClamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func cyberScale(c [3]float64, k float64) [3]float64 {
	return [3]float64{clamp(c[0] * k), clamp(c[1] * k), clamp(c[2] * k)}
}

func cyberAdd(a, b [3]float64) [3]float64 {
	return [3]float64{clamp(a[0] + b[0]), clamp(a[1] + b[1]), clamp(a[2] + b[2])}
}

// cyberScramble hides a part of s behind noise characters: f = 0 everything,
// f = 1 nothing. Which characters are already readable is fixed per line, the
// noise itself changes with tick. mask tells the readable cells.
func cyberScramble(s string, line int, f float64, tick int) (out []rune, mask []bool) {
	j := 0
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if r == ' ' || cyberRnd(line, j, 7) < f {
			out, mask = append(out, r), append(mask, true)
			j += rw
			continue
		}
		for k := 0; k < rw; k++ {
			ph := tick + int(cyberHash(line, j, 3)%5)
			out = append(out, rune(cyberNoise[cyberHash(line, j, ph/3)%uint32(len(cyberNoise))]))
			mask = append(mask, false)
			j++
		}
	}
	return out, mask
}

// ---------------- the frame context ----------------

type cyberCtx struct {
	m    *model
	s    *cyberScr
	g    cyberGlyphs
	W, H int

	t      float64 // seconds, for the style's own motion; 0 in the low-performance mode
	live   bool    // time-based motion is allowed
	moving bool    // … and the music plays
	kick   float64 // beat impulse 0…1 (0 when still)
	glitch bool    // a glitch frame
	gseed  int

	text, dim, deep, play [3]float64
	frame                 [3]float64 // brackets
}

func cyberNewCtx(m *model, W, H int) *cyberCtx {
	c := &cyberCtx{m: m, s: cyberNewScr(W, H), g: cyberGl(), W: W, H: H}
	c.live = !lowPerfOn
	if c.live {
		c.t = time.Since(cyberEpoch).Seconds()
		c.kick = cyberClamp01(m.bt.kick)
		const period = 4.7
		ph := math.Mod(c.t, period)
		c.glitch = ph < 0.14 || (ph > 0.33 && ph < 0.4)
		c.gseed = int(c.t/period)*31 + int(ph*14)
	}
	c.moving = c.live && m.playing && !m.paused
	if !c.moving {
		c.kick = 0
	}
	c.text, c.dim, c.deep, c.play = mustHex(th.Text), mustHex(th.Dim), mustHex(th.Deep), mustHex(th.Play)
	c.frame = lerp3(lerp3(cyberBg, th.C, 0.7), th.A, c.kick*0.7)
	return c
}

func viewCyber(m *model, W, H int) string {
	c := cyberNewCtx(m, W, H)
	if m.karaoke && !m.settings && !m.help {
		c.karaoke()
	} else {
		c.main()
	}
	return c.s.String()
}

// ---------------- the main screen ----------------

func (c *cyberCtx) main() {
	m, s, W, H := c.m, c.s, c.W, c.H
	y := 0
	hasHead := H >= 20
	label := "NETDECK"
	switch {
	case m.settings:
		label = "SYS.CONFIG"
	case m.help:
		label = "SYS.MANUAL"
	}
	if hasHead {
		c.header(0, label, "")
		y = 1
	}
	stripY := y
	bodyY := y + 1
	footY := H - 2
	bodyH := footY - bodyY
	hasTick := H >= 18
	if hasTick {
		bodyH--
		c.ticker(footY - 1)
	}

	rw := max(28, min(100, W*45/100))
	if m.settings || m.help {
		rw = max(28, min(70, W*38/100))
	}
	if m.help && W < 110 {
		rw = 0
	}
	lw := W - rw
	if rw > 0 {
		lw--
	}

	switch {
	case m.settings:
		c.crumb(stripY, !hasHead, "CONFIG")
		c.settingsCol(0, bodyY, lw, bodyH)
	case m.help:
		c.crumb(stripY, !hasHead, "MANUAL")
		c.helpCol(0, bodyY, lw, bodyH)
		m.addArea("vol", 0, 0, W, H)
	default:
		m.addArea("pl", 0, 0, W, bodyY)
		m.addArea("tr", 0, bodyY, lw, bodyH)
		c.strip(stripY, !hasHead)
		c.tracks(0, bodyY, lw, bodyH)
	}
	if rw > 0 {
		c.holo(W-rw, bodyY, rw, bodyH)
	}
	c.rowGlitch(bodyY, bodyH)

	// the prompt / status line and the key hints
	l1, l2 := m.footerLines(1, H-2, H-1, W-1)
	s.put(0, H-2, "▌", cyberYellow, false)
	s.put(0, H-1, "▌", c.deep, false)
	s.blit(1, H-2, W-1, l1)
	s.blit(1, H-1, W-1, l2)
}

// rowGlitch: for a frame or two a stretch of one row changes its colors
func (c *cyberCtx) rowGlitch(y0, h int) {
	if !c.glitch || h < 1 {
		return
	}
	y := y0 + int(cyberHash(c.gseed, 1, 0)%uint32(h))
	x0 := int(cyberHash(c.gseed, 2, 0) % uint32(c.W))
	n := 8 + int(cyberHash(c.gseed, 3, 0)%uint32(max(1, c.W/3)))
	col := cyberPink
	if cyberHash(c.gseed, 4, 0)%3 == 0 {
		col = cyberYellow
	}
	for x := x0; x < x0+n; x++ {
		if cl := c.s.at(x, y); cl != nil && cl.r != 0 && cl.r != ' ' && !cl.hasBg {
			cl.fg = col
		}
	}
}

// leader: a dotted line of n cells
func (c *cyberCtx) leader(x, y, n int, col [3]float64) {
	c.s.fill(x, y, n, c.g.dash, col)
}

func (c *cyberCtx) stateTag() (string, [3]float64) {
	m := c.m
	switch {
	case !m.playing:
		return "IDLE", c.dim
	case m.buffering:
		return "SYNC", th.A
	case m.paused:
		return "HOLD", th.B
	}
	return "PLAY", c.play
}

// header: the top line — logo, section, a dotted leader, tags and the clock
func (c *cyberCtx) header(y int, label, extra string) {
	m, s, W := c.m, c.s, c.W
	x := s.grad(0, y, c.g.logo+" BLANKCLOUD", th.A, th.B, true)
	x = s.put(x+1, y, "//", c.deep, false)
	x = s.put(x, y, label, c.dim, false)

	// right side, from the right edge inwards; pieces drop when there is no room
	clock := time.Now().Format("15:04")
	state, sc := c.stateTag()
	addr := fmt.Sprintf("0x%04X", int(m.pos*441)&0xFFFF)
	rx := W - 1 - len(clock)
	s.put(rx, y, clock, c.text, false)
	room := rx - x - 4
	if extra != "" {
		room -= min(runewidth.StringWidth(extra), 24) + 3
	}
	if room >= len(state)+3 {
		rx -= len(state) + 3
		s.put(rx, y, "[", c.deep, false)
		s.put(rx+1, y, state, sc, true)
		s.put(rx+1+len(state), y, "]", c.deep, false)
		room -= len(state) + 3
	}
	if room >= len(addr)+1 {
		rx -= len(addr) + 1
		s.put(rx, y, addr, lerp3(cyberBg, th.C, 0.8), false)
		room -= len(addr) + 1
	}
	if n := runewidth.StringWidth(th.Name) + 5; room >= n+8 {
		rx -= n
		s.put(rx, y, "THM:", c.deep, false)
		s.put(rx+4, y, th.Name, c.dim, false)
	}
	if extra != "" {
		ex := trunc(extra, rx-x-5)
		x = s.put(x+1, y, c.g.cutL, th.A, false)
		ex0 := x + 1
		x = s.put(x+1, y, ex, c.text, true)
		if np := m.nowPlaying(); m.karaoke && np != nil { // the karaoke: "artist — title", both clickable
			aw := 0
			if np.Artist != "" {
				aw = min(runewidth.StringWidth(np.Artist), x-ex0)
				m.addZone(ex0, y, aw, 1, "artist", 0, "")
				aw += 3 // " — "
			}
			if x-ex0 > aw {
				m.addZone(ex0+aw, y, x-ex0-aw, 1, "song", 0, "")
			}
		}
	}
	if n := rx - x - 2; n > 0 {
		c.leader(x+1, y, n, c.deep)
		if c.glitch && n > 6 { // a burst of noise runs through the leader
			gx := x + 1 + int(cyberHash(c.gseed, 5, 0)%uint32(n-5))
			for i := 0; i < 5; i++ {
				s.set(gx+i, y, c.g.noise[cyberHash(c.gseed, 6, i)%uint32(len(c.g.noise))], cyberPink)
			}
		}
	}
}

// crumb: the line under the header on the settings / help screens
func (c *cyberCtx) crumb(y int, logo bool, name string) {
	s := c.s
	x := 0
	if logo {
		x = s.grad(0, y, c.g.logo, th.A, th.B, true) + 1
	}
	x = s.put(x, y, c.g.cutL, th.B, false)
	x = s.putBg(x, y, " SYS ", cyberBg, th.B, true)
	x = s.put(x, y, c.g.cutR, th.B, false)
	for _, p := range []string{"ROOT", "DECK", name} {
		x = s.put(x+1, y, "//", c.deep, false)
		col := c.dim
		if p == name {
			col = th.A
		}
		x = s.put(x+1, y, p, col, p == name)
	}
	c.leader(x+1, y, c.W-x-2, c.deep)
}

// strip: the playlists as a channel strip of tabs; the selected one stays visible
func (c *cyberCtx) strip(y int, logo bool) {
	m, s, g, W := c.m, c.s, c.g, c.W
	ls := m.lists()
	x := 0
	if logo {
		x = s.grad(0, y, g.logo, th.A, th.B, true) + 1
	}
	lc := c.dim
	if m.focus == 0 && m.input != inAddTo {
		lc = cyberYellow
	}
	x = s.put(x, y, "CH", lc, true)
	x = s.put(x, y, "//", c.deep, false)
	maxName := 14
	if W >= 110 {
		maxName = 20
	}
	name := func(i int) string {
		n := trunc(ls[i].Name, maxName)
		if m.isSearch(ls[i]) {
			n = G.Search + " " + n
		}
		return n
	}
	width := func(i int) int { return runewidth.StringWidth(name(i)) + len(fmt.Sprint(len(ls[i].Tracks))) + 5 }
	x0 := x + 1         // one cell for the "more on the left" mark
	avail := W - 2 - x0 // … and two on the right
	n := len(ls)
	if n == 0 {
		return
	}
	cur := max(0, min(n-1, m.plCur))
	off := max(0, min(n-1, m.plOff))
	if cur < off {
		off = cur
	}
	span := func(a, b int) int { // cells of the tabs a…b
		t := 0
		for i := a; i <= b; i++ {
			t += width(i)
		}
		return t
	}
	for off < cur && span(off, cur) > avail {
		off++
	}
	for off > 0 && span(off-1, n-1) <= avail {
		off--
	}
	m.plOff = off
	if off > 0 {
		s.put(x, y, g.moreL, th.B, true)
		m.addZone(x, y, 1, 1, "pl", off-1, "")
	}
	x = x0
	last := off - 1
	own := m.ownCount()
	pinned := own < n && off == 0 && span(0, n-1) <= avail // the recommendations at the right end
	for i := off; i < n; i++ {
		w := width(i)
		if x+w > x0+avail && i > off {
			break
		}
		if pinned && i == own { // the gap up to them: a leader
			rx := x0 + avail - span(own, n-1)
			if rx-x > 2 {
				c.leader(x+1, y, rx-x-2, c.deep)
			}
			x = rx
		}
		cnt := fmt.Sprint(len(ls[i].Tracks))
		m.addZone(x, y, w, 1, "pl", i, "")
		switch {
		case i == cur && m.focus == 0:
			s.put(x, y, g.cutL, th.A, false)
			xx := s.putBg(x+1, y, " "+name(i)+" ", cyberBg, th.A, true)
			xx = s.putBg(xx, y, cnt+" ", lerp3(cyberBg, th.A, 0.35), th.A, false)
			s.put(xx, y, g.cutR, th.A, false)
		case i == cur:
			s.put(x, y, g.cutL, c.deep, false)
			xx := s.putBg(x+1, y, " "+name(i)+" ", c.text, c.deep, true)
			xx = s.putBg(xx, y, cnt+" ", c.dim, c.deep, false)
			s.put(xx, y, g.cutR, c.deep, false)
		default:
			col := c.text
			if m.isSearch(ls[i]) {
				col = th.A
			} else if m.isRec(ls[i]) {
				col = th.B
			}
			xx := s.put(x+2, y, name(i), col, false)
			s.put(xx+1, y, cnt, c.dim, false)
			if i+1 != cur {
				s.put(x+w-1, y, "/", c.deep, false)
			}
		}
		x += w
		last = i
	}
	if last < n-1 {
		s.put(W-1, y, g.moreR, th.B, true)
		m.addZone(W-1, y, 1, 1, "pl", last+1, "")
		x++
	}
	if rest := W - 2 - x; rest > 1 {
		c.leader(x+1, y, rest, c.deep)
	}
}

// colHead: the open "frame" of a column — a bracket, a tag, the title, a leader
func (c *cyberCtx) colHead(x, y, w int, tag, title, info string, focus bool) {
	s, g := c.s, c.g
	bc, tc := lerp3(cyberBg, th.C, 0.55), c.dim
	if focus {
		bc, tc = th.B, th.A
	}
	s.put(x, y, g.tl+g.hv, bc, false)
	s.put(x+w-2, y, g.hv+g.tr, bc, false)
	iw := runewidth.StringWidth(info)
	if iw > 0 && w < 30+iw {
		info, iw = "", 0
	}
	cx := s.put(x+3, y, tag, c.deep, false)
	cx = s.put(cx, y, trunc(title, w-9-len(tag)-iw), tc, focus)
	end := x + w - 3
	if iw > 0 {
		end -= iw + 1
		s.put(end+1, y, info, c.dim, false)
	}
	if n := end - cx - 1; n > 0 {
		c.leader(cx+1, y, n, lerp3(cyberBg, bc, 0.55))
	}
}

func (c *cyberCtx) colFoot(x, y, w int, note string, focus bool) {
	s, g := c.s, c.g
	bc := lerp3(cyberBg, th.C, 0.55)
	if focus {
		bc = th.B
	}
	s.put(x, y, g.bl+g.hv, bc, false)
	s.put(x+w-2, y, g.hv+g.br, bc, false)
	nw := runewidth.StringWidth(note)
	if nw+8 > w {
		note, nw = "", 0
	}
	c.leader(x+3, y, w-6-nw-1, lerp3(cyberBg, bc, 0.4))
	s.put(x+w-3-nw, y, note, c.deep, false)
}

// hexLine: a line of a memory dump (filler for empty parts of a column)
func (c *cyberCtx) hexLine(x, y, w, row int, zero bool) {
	s := c.s
	if w < 8 {
		return
	}
	col := lerp3(cyberBg, c.deep, 0.85)
	cx := s.put(x, y, fmt.Sprintf("%04X", (0x3F00+row*0x10)&0xFFFF), lerp3(cyberBg, th.C, 0.4), false) + 2
	nb := (x + w - cx + 1) / 3
	hot := -1
	if c.live && nb > 0 {
		hot = (int(c.t*5) + row*7) % (nb * 3)
	}
	for i := 0; i < nb; i++ {
		b := int(cyberHash(row, i, 9) % 256)
		if zero {
			b = 0
		}
		cc := col
		if i == hot {
			cc = lerp3(cyberBg, th.A, 0.7)
		}
		s.put(cx+i*3, y, fmt.Sprintf("%02X", b), cc, false)
	}
}

// tracks: the data stream — the tracks of the selected playlist with line addresses
func (c *cyberCtx) tracks(x, y, w, h int) {
	m, s := c.m, c.s
	focus := m.focus == 1 || m.input == inAddTo
	foot := h >= 16
	rows := h - 1
	if foot {
		rows--
	}
	aw := 0 // the address gutter
	switch {
	case w >= 64:
		aw = 7
	case w >= 40:
		aw = 5
	}
	iw := w - aw - 2 // one cell for the scroll mark, one spare
	cy := y + 1
	z0 := len(m.zones)
	title, lines := m.panelTracks(x+aw, cy, iw, rows)
	if len(lines) > rows {
		lines = lines[:rows]
	}
	// rows that did not fit must not stay clickable
	kept := m.zones[:z0]
	for _, z := range m.zones[z0:] {
		if z.y1 <= cy+rows {
			kept = append(kept, z)
		}
	}
	m.zones = kept
	for i, ln := range lines {
		s.blit(x+aw, cy+i, iw, ln)
	}

	pl := m.curList()
	n := 0
	if pl != nil {
		n = len(pl.Tracks)
	}
	np := m.nowPlaying()
	// the gutter: a hex address per track row
	if aw > 0 {
		addr := make(map[int]zone, rows)
		for _, z := range m.zones[z0:] {
			if z.id == "tr" || z.id == "pick" {
				addr[z.y0] = z
			}
		}
		grow := -1
		if c.glitch {
			grow = int(cyberHash(c.gseed, 8, 0) % uint32(max(1, rows)))
		}
		for i := 0; i < len(lines); i++ {
			z, ok := addr[cy+i]
			if !ok {
				if n > 0 {
					s.put(x+aw-3, cy+i, "··", c.deep, false)
				}
				continue
			}
			a := fmt.Sprintf("%04X", (0x0400+z.v*0x10)&0xFFFF)
			if aw >= 7 {
				a = "0x" + a
			}
			col := lerp3(cyberBg, th.C, 0.75)
			bold := false
			switch {
			case z.id == "pick" && z.v == m.pickCur, z.id == "tr" && z.v == m.trCur && m.input != inAddTo:
				col, bold = c.dim, true
				if focus {
					col = cyberYellow
				}
			case z.id == "tr" && np != nil && pl != nil && z.v < n && trackKey(*np) == trackKey(pl.Tracks[z.v]) && m.qName == pl.Name:
				col = c.play
			}
			if i == grow {
				r, _ := cyberScramble(a, i, 0.3, c.gseed)
				a, col = string(r), cyberPink
			}
			s.put(x, cy+i, a, col, bold)
		}
	}
	// the rest of the column: a faint memory dump
	if rest := rows - len(lines); rest >= 3 && iw >= 24 {
		for i := len(lines) + 1; i < rows; i++ {
			c.hexLine(x+aw, cy+i, min(iw-2, 3*16+6), i, n == 0)
		}
	}
	// scroll mark
	if n > rows && m.input != inAddTo && rows > 2 {
		th0 := max(1, rows*rows/n)
		pos := 0
		if n > 1 {
			pos = m.trCur * (rows - th0) / (n - 1)
		}
		sc := c.dim
		if focus {
			sc = th.B
		}
		for i := 0; i < rows; i++ {
			if i >= pos && i < pos+th0 {
				s.put(x+w-1, cy+i, c.g.thumb, sc, false)
			} else {
				s.put(x+w-1, cy+i, c.g.vdot, c.deep, false)
			}
		}
	}

	info := ""
	if n > 0 && m.input != inAddTo {
		info = fmt.Sprintf("%03d/%03d", min(n, m.trCur+1), n)
		if pl := m.curList(); pl != nil {
			if d := listDur(pl.Tracks); d != "" && w >= 44 {
				info = "T+" + d + " " + info
			}
		}
	}
	c.colHead(x, y, w, "DATA//", title, info, focus)
	if foot {
		c.colFoot(x, y+h-1, w, fmt.Sprintf("EOF 0x%04X", (0x0400+n*0x10)&0xFFFF), focus)
	}
}

// settingsCol: the settings list
func (c *cyberCtx) settingsCol(x, y, w, h int) {
	m, s := c.m, c.s
	foot := h >= 16
	rows := h - 1
	if foot {
		rows--
	}
	m.addArea("set", x, y, w, h)
	lines := m.panelSettings(x+2, y+1, w-4, rows)
	for i, ln := range lines {
		if i >= rows {
			break
		}
		s.blit(x+2, y+1+i, w-4, ln)
	}
	n := len(m.setRows())
	c.colHead(x, y, w, "SYS//", "CONFIG", fmt.Sprintf("%02d/%02d", min(n, m.setCur+1), n), true)
	if foot {
		c.colFoot(x, y+h-1, w, "WRITE-ENABLED", true)
	}
}

// helpCol: the help text; two columns when it is wide enough, pages when it is too long
func (c *cyberCtx) helpCol(x, y, w, h int) {
	m, s := c.m, c.s
	foot := h >= 16
	rows := h - 1
	if foot {
		rows--
	}
	cols := 1
	cw := w - 4
	if w >= 112 {
		cols, cw = 2, (w-6)/2
	}
	all := m.helpLines(cw)
	if len(all) > rows*cols { // tight: the blank lines go first
		var t []string
		for _, l := range all {
			if strings.TrimSpace(l) != "" {
				t = append(t, l)
			}
		}
		all = t
	} else if len(all) > 0 && all[0] == "" {
		all = all[1:]
	}
	per := max(1, rows*cols)
	pages := (len(all) + per - 1) / per
	page := 0
	if pages > 1 && c.live {
		page = int(c.t/6) % pages
	}
	for i := 0; i < per; i++ {
		k := page*per + i
		if k >= len(all) {
			break
		}
		s.blit(x+2+(i/rows)*(cw+2), y+1+i%rows, cw, all[k])
	}
	info := ""
	if pages > 1 {
		info = fmt.Sprintf("PAGE %d/%d", page+1, pages)
	}
	c.colHead(x, y, w, "SYS//", "MANUAL", info, true)
	if foot {
		c.colFoot(x, y+h-1, w, "READ-ONLY", true)
	}
}

// ticker: one line of running text
func (c *cyberCtx) ticker(y int) {
	m, s, W := c.m, c.s, c.W
	type seg struct {
		s   string
		col [3]float64
	}
	sep := seg{"  //  ", c.deep}
	var segs []seg
	add := func(k, v string, col [3]float64) {
		segs = append(segs, seg{k + " ", lerp3(cyberBg, th.C, 0.8)}, seg{sanitize(v), col}, sep)
	}
	if np := m.nowPlaying(); np != nil {
		add("NOW", np.Display(), c.text)
		if m.qIdx+1 < len(m.queue) && !m.shuffle {
			add("NEXT", m.queue[m.qIdx+1].Display(), c.dim)
		}
		add("QUEUE", fmt.Sprintf("%02d/%02d", m.qIdx+1, len(m.queue)), c.dim)
	} else {
		add("NO CARRIER", T("hintSearch"), c.dim)
	}
	add("VOL", fmt.Sprintf("%03d", m.vol), c.dim)
	add("THEME", th.Name, c.dim)
	add("NODE", fmt.Sprintf("0x%04X", cyberHash(len(m.queue), m.qIdx, 1)&0xFFFF), c.dim)
	type tc struct {
		r   rune
		col [3]float64
	}
	var cells []tc
	for _, sg := range segs {
		for _, r := range sg.s {
			if runewidth.RuneWidth(r) > 0 {
				cells = append(cells, tc{r, sg.col})
			}
		}
	}
	x := s.put(0, y, "TX", cyberYellow, true)
	x = s.put(x, y, G.Arrow, cyberYellow, false) + 1
	if len(cells) == 0 {
		return
	}
	off := 0
	if c.live {
		off = int(c.t*7) % len(cells)
	}
	for i := 0; x < W-1; i++ {
		cl := cells[(off+i)%len(cells)]
		if x+runewidth.RuneWidth(cl.r) > W-1 {
			break
		}
		x = s.put(x, y, string(cl.r), cl.col, false)
	}
}

// ---------------- the hologram (now playing) ----------------

type cyberRead struct {
	k, v string
	lvl  float64
}

// reads: the telemetry readouts — made-up numbers that follow the music levels
func (c *cyberCtx) reads() []cyberRead {
	m := c.m
	var sum, pk float64
	pi := 0
	for i, v := range m.eq {
		sum += v
		if v > pk {
			pk, pi = v, i
		}
	}
	avg := sum / eqBars
	if !m.playing {
		avg, pk, pi = 0, 0, 0
	}
	sig, bps, amp, frq := 0, 0, -60.0, "---"
	if m.playing {
		sig = int(38 + 60*avg)
		bps = 192 + int(128*m.eq[3])
		amp = -24 + 24*avg
		if hz := 60 * math.Pow(2, float64(pi)*0.52); hz >= 1000 {
			frq = fmt.Sprintf("%.1fk", hz/1000)
		} else {
			frq = fmt.Sprintf("%dHz", int(hz))
		}
	}
	deg := int(m.angle/(2*math.Pi)*360+360) % 360
	frac := 0.0
	if m.dur > 0 {
		frac = cyberClamp01(m.pos / m.dur)
	}
	return []cyberRead{
		{"SIG", fmt.Sprintf("%d%%", sig), avg},
		{"BPS", fmt.Sprintf("%dk", bps), m.eq[3] * avg * 2},
		{"AMP", fmt.Sprintf("%+.1f", amp), pk},
		{"FRQ", frq, float64(pi) / (eqBars - 1)},
		{"ROT", fmt.Sprintf("%03d", deg), float64(deg) / 360},
		{"BUF", fmt.Sprintf("%04X", int(m.pos*441)&0xFFFF), frac},
		{"QUE", fmt.Sprintf("%02d/%02d", min(len(m.queue), m.qIdx+1), len(m.queue)), float64(m.qIdx+1) / float64(max(1, len(m.queue)))},
		{"VOL", fmt.Sprintf("%03d", m.vol), float64(m.vol) / 200},
		{"KCK", fmt.Sprintf("%02d", int(c.kick*99)), c.kick},
	}
}

// readout: one telemetry row — label, dotted leader, value, a small level bar
func (c *cyberCtx) readout(x, y, w int, r cyberRead) {
	s := c.s
	bw := 0
	if w >= 20 {
		bw = 5
	}
	vw := w - bw
	if bw > 0 {
		vw--
	}
	s.put(x, y, r.k, c.dim, false)
	v := runewidth.Truncate(r.v, max(0, vw-4), "")
	vx := x + vw - len(v)
	if n := vx - x - 5; n > 0 {
		s.fill(x+4, y, n, "·", c.deep)
	}
	s.put(vx, y, v, c.text, false)
	if bw > 0 {
		on := int(cyberClamp01(r.lvl)*float64(bw) + 0.5)
		for i := 0; i < bw; i++ {
			if i < on {
				s.put(x+w-bw+i, y, c.g.volOn, lerp3(th.C, th.A, float64(i)/float64(bw-1)), false)
			} else {
				s.put(x+w-bw+i, y, c.g.volOff, c.deep, false)
			}
		}
	}
}

// spectrum: the vertical spectrum along the right edge — one band per row,
// the low ones at the bottom, bars growing from the edge to the left
func (c *cyberCtx) spectrum(x, y, w, h int) {
	m, s := c.m, c.s
	s.put(x+w-3, y, "SPC", lerp3(cyberBg, th.C, 0.6), false)
	rows := h - 1
	for r := 0; r < rows; r++ {
		f := float64(rows-1-r) / float64(max(1, rows-1)) * (eqBars - 1)
		i := int(f)
		v := m.eq[i]
		if i+1 < eqBars {
			k := f - float64(i)
			v = v*(1-k) + m.eq[i+1]*k
		}
		if !m.playing {
			v = 0
		}
		half := int(cyberClamp01(v)*float64(w*2) + 0.5)
		for j := 0; j < w; j++ { // j = cells from the right edge
			lit := half - j*2
			u := float64(j) / float64(max(1, w-1))
			col := lerp3(th.C, th.A, math.Min(1, u*1.5))
			if u > 0.66 {
				col = lerp3(th.A, th.B, (u-0.66)*3)
			}
			if j == w-1 && lit >= 1 {
				col = cyberYellow
			}
			switch {
			case lit >= 2:
				s.set(x+w-1-j, y+1+r, '▄', col)
			case lit == 1:
				s.set(x+w-1-j, y+1+r, c.g.half, col)
			case j == 0:
				s.set(x+w-1, y+1+r, c.g.half, c.deep)
			}
		}
	}
}

// holoCover: the cover as a hologram — turned by m.angle, tinted with the theme,
// with scan lines and a beam that sweeps down
func (c *cyberCtx) holoCover(x0, y0, w, h int) {
	m, s := c.m, c.s
	cv := m.cover
	if cv == nil || cv.n == 0 || w < 2 || h < 1 {
		return
	}
	cos, sin := math.Cos(m.angle), math.Sin(m.angle)
	const d = 3.2
	back := cos < 0
	shade := 0.45 + 0.55*math.Abs(cos)
	ascii := m.artMode == 0
	sub := 2
	if ascii {
		sub = 1
	}
	rows := h * sub
	n := cv.n
	beam := 0.3 * float64(rows)
	if c.moving {
		beam = math.Mod(c.t*0.4, 1)*float64(rows+8*sub) - 4*float64(sub)
	}
	bw := 1.6 * float64(sub)
	gband, gshift := -99, 0
	if c.glitch {
		gband = int(cyberHash(c.gseed, 12, 0) % uint32(rows))
		gshift = int(cyberHash(c.gseed, 13, 0)%5) - 2
		if gshift == 0 {
			gshift = 2
		}
	}
	// color of the sub-pixel (col, srow); ok = false → outside the cover
	px := func(col, srow int) (out [3]float64, lum float64, ok bool) {
		inBand := srow >= gband && srow < gband+sub
		if inBand {
			col += gshift
		}
		sx := (float64(col)+0.5)/float64(w)*2 - 1
		sy := (float64(srow)+0.5)/float64(rows)*2 - 1
		den := d*cos + sx*sin
		if math.Abs(den) < 1e-4 {
			return
		}
		tx := sx * d / den
		if tx < -1 || tx > 1 {
			return
		}
		ty := sy / (d / (d - tx*sin))
		if ty < -1 || ty > 1 {
			return
		}
		p := cv.px[int((ty+1)/2*float64(n-1)+0.5)*n+int((tx+1)/2*float64(n-1)+0.5)]
		v := [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
		k := shade
		if back {
			v = lerp3(v, th.Back, 0.6)
			k *= 0.5
		}
		lum = (0.3*v[0] + 0.59*v[1] + 0.11*v[2]) / 255
		v = lerp3(v, cyberScale(lerp3(th.C, th.A, lum), 0.35+0.95*lum), 0.4) // hologram tint
		if ascii {                                                           // glyphs need more color than half-blocks
			if mx := max(v[0], v[1], v[2]); mx > 0 {
				v = cyberScale(v, math.Min(255/mx, 1.7))
			}
		}
		if srow%2 == 1 { // scan lines
			k *= 0.6
		}
		k *= 0.9 + 0.2*c.kick
		v = cyberScale(v, k)
		if db := math.Abs(float64(srow) + 0.5 - beam); db < bw {
			v = lerp3(v, lerp3(th.A, cyberWhite, 0.55), (1-db/bw)*0.6)
		}
		if inBand {
			v = lerp3(v, cyberPink, 0.5)
		}
		return v, lum, true
	}
	for row := 0; row < h; row++ {
		onBeam := math.Abs((float64(row)+0.5)*float64(sub)-beam) < float64(sub)
		for col := 0; col < w; col++ {
			x, y := x0+col, y0+row
			empty := func() { // the projection volume around a turned cover
				switch {
				case onBeam:
					s.put(x, y, c.g.dash, lerp3(cyberBg, th.A, 0.45), false)
				case col%4 == 1 && row%2 == 0:
					s.put(x, y, "·", lerp3(cyberBg, th.C, 0.4), false)
				}
			}
			if ascii {
				v, lum, ok := px(col, row)
				if !ok {
					empty()
					continue
				}
				ch := ramp[min(len(ramp)-1, 1+int(lum*float64(len(ramp)-1)))]
				s.set(x, y, rune(ch), v)
				continue
			}
			v1, _, ok1 := px(col, row*2)
			v2, _, ok2 := px(col, row*2+1)
			switch {
			case ok1 && ok2:
				s.putBg(x, y, "▀", v1, v2, false)
			case ok1:
				s.set(x, y, '▀', v1)
			case ok2:
				s.set(x, y, '▄', v2)
			default:
				empty()
			}
		}
	}
}

// brackets: the four target brackets around a rectangle (they sit beside it)
func (c *cyberCtx) brackets(x, y, w, h int, col [3]float64) {
	s, g := c.s, c.g
	s.put(x-1, y, g.ctl, col, false)
	s.put(x+w, y, g.ctr, col, false)
	s.put(x-1, y+h-1, g.cbl, col, false)
	s.put(x+w, y+h-1, g.cbr, col, false)
}

// btn: a player button as a bracket tag; lit when on. Returns the x after it.
func (c *cyberCtx) btn(x, y int, label, act string, on bool) int {
	m, s := c.m, c.s
	x0 := x
	if on {
		x = s.putBg(x, y, "["+label+"]", cyberBg, c.play, true)
	} else {
		x = s.put(x, y, "[", c.dim, false)
		x = s.put(x, y, label, c.text, false)
		x = s.put(x, y, "]", c.dim, false)
	}
	m.addZone(x0, y, x-x0, 1, "btn", 0, act)
	return x
}

func (c *cyberCtx) liked() bool {
	m := c.m
	np := m.nowPlaying()
	if np == nil || len(m.lib.Playlists) == 0 {
		return false
	}
	for _, t := range m.lib.Playlists[0].Tracks {
		if trackKey(t) == trackKey(*np) {
			return true
		}
	}
	return false
}

func (c *cyberCtx) playGlyph() string {
	if c.m.playing && !c.m.paused {
		return G.Pause
	}
	return G.Play
}

func (c *cyberCtx) repLabel() string {
	return []string{G.Rep + " OFF", G.Rep + " ALL", G.Rep + " ONE", G.Wave + " SIM"}[c.m.repeat%4]
}

// volume: "VOL" + a bar of 10 cells (0…200) + the number; 18 cells
func (c *cyberCtx) volume(x, y int) {
	m, s := c.m, c.s
	s.put(x, y, "VOL", c.dim, false)
	vb := (m.vol*10 + 100) / 200
	for i := 0; i < 10; i++ {
		switch {
		case i < vb && i >= 5:
			s.put(x+4+i, y, c.g.volOn, lerp3(th.A, th.B, float64(i-5)/4), false)
		case i < vb:
			s.put(x+4+i, y, c.g.volOn, lerp3(th.C, th.A, float64(i)/4), false)
		default:
			s.put(x+4+i, y, c.g.volOff, c.deep, false)
		}
	}
	m.addZone(x+4, y, 10, 1, "vol", 0, "")
	s.put(x+15, y, fmt.Sprintf("%03d", m.vol), c.text, false)
}

// charge: the progress as a segmented charge bar of w cells (the seek zone)
func (c *cyberCtx) charge(x, y, w int) (head int) {
	m, s := c.m, c.s
	frac := -1.0
	if m.dur > 0 && m.playing {
		frac = cyberClamp01(m.pos / m.dur)
	}
	head = int(frac*float64(w-1) + 0.5)
	for i := 0; i < w; i++ {
		switch {
		case frac < 0 || i > head:
			s.put(x+i, y, c.g.segOff, c.deep, false)
		case i == head:
			col := cyberYellow
			if c.moving && int(c.t*2)%2 == 1 {
				col = lerp3(cyberYellow, th.A, 0.6)
			}
			s.put(x+i, y, c.g.segOn, col, true)
		default:
			s.put(x+i, y, c.g.segOn, lerp3(th.C, th.A, float64(i)/float64(max(1, w-1))), false)
		}
	}
	m.addZone(x, y, w, 1, "seek", 0, "")
	if frac < 0 {
		return -1
	}
	return head
}

func (c *cyberCtx) srcTag(x, y int, src string) {
	col, ok := map[string][3]float64{"yt": mustHex(string(colRed)), "sc": mustHex(string(colOrange)), "sp": mustHex(string(colGreen))}[src]
	if !ok {
		return
	}
	c.s.put(x, y, "[", c.deep, false)
	c.s.put(x+1, y, strings.ToUpper(src), col, false)
	c.s.put(x+3, y, "]", c.deep, false)
}

// titleLine: the track title with a chromatic edge; on a glitch frame a few of
// its characters are swapped for noise
func (c *cyberCtx) titleLine(x, y, w int, title string, on bool) {
	s := c.s
	t := trunc(title, w-3)
	col := c.text
	if !on {
		col = c.dim
	}
	s.put(x, y, "▌", cyberPink, false)
	if c.glitch && on {
		rs, mask := cyberScramble(t, 0, 0.72, c.gseed)
		xx := x + 1
		for i, r := range rs {
			cc := col
			if !mask[i] {
				cc = []([3]float64){cyberPink, th.A, cyberYellow}[i%3]
			}
			xx = s.put(xx, y, string(r), cc, true)
		}
		s.put(xx, y, "▐", th.A, false)
		return
	}
	xx := s.put(x+1, y, t, col, true)
	s.put(xx, y, "▐", th.A, false)
}

// holo: the right side — the hologram of the cover with everything about the playing track
func (c *cyberCtx) holo(px, py, pw, ph int) {
	m, s, g := c.m, c.s, c.g
	m.addArea("vol", px, py, pw, ph)
	sw := 3
	switch {
	case pw >= 60:
		sw = 7
	case pw >= 38:
		sw = 5
	}
	if eqMode(m.cfg) == eqOrb && pw >= 46 && ph >= 8 { // the Pulsar in the signal column: acid yellow into the theme, a thin hot rim
		sw = 13
		x0 := px + pw - sw
		s.put(x0+sw-3, py, "PLS", lerp3(cyberBg, th.C, 0.6), false)
		oh := min(7, ph-2)
		oy := py + 1 + (ph-1-oh)/2
		sk := &orbSkin{a: cyberYellow, b: th.B, c: th.A, bg: cyberBg, thin: 0.4}
		for j, ln := range m.viewOrbSkin(sw, oh, sk) {
			s.blit(x0, oy+j, sw, ln)
		}
		for r := py + 1; r < py+ph; r++ { // the rail the column hangs on
			if r < oy-1 || r > oy+oh {
				s.set(x0+sw-1, r, '▏', lerp3(cyberBg, th.C, 0.5))
			}
		}
	} else {
		c.spectrum(px+pw-sw, py, sw, ph)
	}
	iw := pw - sw - 1 // columns px … px+iw-1
	np := m.nowPlaying()

	// the head line
	state, sc := c.stateTag()
	x := s.put(px, py, g.tl+g.hv, c.frame, false)
	x = s.put(x+1, py, "HOLO", th.A, true)
	x = s.put(x, py, "//", c.deep, false)
	x = s.put(x, py, fmt.Sprintf("%02X", int(m.angle/(2*math.Pi)*255)&0xFF), c.dim, false)
	tagX := px + iw - 3 - len(state) - 2
	c.leader(x+1, py, tagX-x-2, lerp3(cyberBg, c.frame, 0.5))
	s.put(tagX, py, "[", c.deep, false)
	s.put(tagX+1, py, state, sc, true)
	s.put(tagX+1+len(state), py, "]", c.deep, false)
	s.put(px+iw-2, py, g.hv+g.tr, c.frame, false)

	// how the rows are shared
	oneRow := iw >= 44 // the transport buttons and the volume share a row
	fixed := 6         // title, artist, bar, two rows of buttons, volume
	if oneRow {
		fixed = 5
	}
	room := ph - 1 - fixed
	rd := 0 // cells kept for the readouts beside the cover
	if iw >= 30 {
		rd = max(11, min(26, iw*3/10))
	}
	cwMax := iw - 3
	if rd > 0 {
		cwMax = iw - 4 - rd
	}
	opt := 0
	switch {
	case room >= 18:
		opt = 5
	case room >= 9:
		opt = 2
	}
	ch := max(3, min(cwMax/2, room-opt))
	cw := ch * 2
	spare := ph - 1 - ch - fixed
	take := func() bool {
		if spare > 0 {
			spare--
			return true
		}
		return false
	}
	cvx := px + 2
	beside := iw-cw-5 >= 9
	if !beside {
		cvx = px + (iw-cw)/2
	}
	tele := !beside && take()
	gapT := take()
	ruler := take()
	queue := take()
	foot := take()
	gapB := take()
	title, artist := T("silence"), T("hintSearch")
	if np != nil {
		title, artist = np.Title, np.Artist
	}
	// a big window: the title in big letters with a real chromatic split
	var bigT [][]cyberCell
	if iw >= 56 && spare >= 6 {
		ts := sanitize(title)
		if c.glitch && np != nil {
			rs, _ := cyberScramble(ts, 0, 0.72, c.gseed)
			ts = string(rs)
		}
		if bigT = c.bigBlock(ts, 10, iw-2, min(7, spare), np == nil); bigT != nil {
			spare -= len(bigT) - 1
		}
	}

	// the cover
	y := py + 1
	c.holoCover(cvx, y, cw, ch)
	c.brackets(cvx, y, cw, ch, lerp3(c.frame, cyberYellow, 0.25+0.5*c.kick))
	m.addZone(cvx, y, cw, ch, "cover", 0, "")
	reads := c.reads()
	if beside {
		rx := cvx + cw + 3
		rw := px + iw - 1 - rx
		s.put(rx, y, "TLM", th.B, true)
		s.put(rx+3, y, "//", c.deep, false)
		if rw >= 16 {
			s.put(rx+5, y, "LIVE FEED", c.dim, false)
		}
		step := 1
		if ch-1 >= 2*len(reads) {
			step = 2
		}
		ry := y + 1
		if step == 2 {
			ry = y + 2
		}
		k := 0
		for ; k < len(reads) && ry < y+ch; k, ry = k+1, ry+step {
			c.readout(rx, ry, rw, reads[k])
		}
		for ry++; ry < y+ch; ry++ {
			c.hexLine(rx, ry, rw, ry, !m.playing)
		}
	}
	y += ch
	if gapT {
		y++
	}

	// title, artist
	if bigT != nil {
		if np != nil {
			m.addZone(px+1, y, iw-2, len(bigT), "song", 0, "")
		}
		for _, line := range bigT {
			copy(s.cells[y*s.w+px+1:y*s.w+px+1+iw-2], line)
			y++
		}
	} else {
		c.titleLine(px+1, y, iw-2, title, np != nil)
		if np != nil {
			m.addNowLink(px+2, y, trunc(title, iw-5), "song")
		}
		y++
	}
	s.put(px+1, y, "//", c.deep, false)
	if np != nil {
		a := trunc(artist, iw-10)
		if a != "" {
			s.put(px+4, y, a, th.B, false)
			m.addNowLink(px+4, y, a, "artist")
		}
		c.srcTag(px+iw-5, y, np.Source)
		if strings.TrimSpace(srcTag(np.Source)) != "" {
			m.addZone(px+iw-5, y, 4, 1, "song", 0, "")
		}
	} else {
		s.put(px+4, y, trunc(artist, iw-6), c.dim, false)
	}
	y++
	if tele {
		c.teleLine(px+1, y, iw-2, reads)
		y++
	}

	// the charge bar
	tpos, tdur := fmtDur(m.pos), fmtDur(m.dur)
	bx := px + 1 + len(tpos) + 1
	bw := px + iw - 1 - len(tdur) - 1 - bx
	s.put(px+1, y, tpos, c.text, false)
	head := c.charge(bx, y, bw)
	s.put(bx+bw+1, y, tdur, c.dim, false)
	y++
	if ruler {
		s.fill(bx, y, bw, "·", c.deep)
		if head >= 0 {
			pct := fmt.Sprintf("%d%%", int(m.pos/m.dur*100+0.5))
			s.put(bx+head, y, g.up, cyberYellow, false)
			if head+2+len(pct) < bw {
				s.put(bx+head+1, y, " "+pct+" ", c.text, false)
			} else {
				s.put(bx+head-len(pct)-2, y, " "+pct+" ", c.text, false)
			}
			if rem := "-" + fmtDur(m.dur-m.pos); bw >= 30 && head < bw-len(rem)-8 {
				s.put(bx+bw-len(rem), y, rem, c.dim, false)
			}
		}
		y++
	}
	if gapB {
		y++
	}

	// buttons, volume
	x = px + 1
	x = c.btn(x, y, G.Prev, "prev", false) + 1
	x = c.btn(x, y, c.playGlyph(), "play", m.playing && !m.paused) + 1
	x = c.btn(x, y, G.Next, "next", false) + 1
	c.btn(x, y, "♥", "like", c.liked())
	if oneRow {
		c.volume(px+iw-1-18, y)
	}
	y++
	wl, sl := G.Wave+" WAVE", G.Shuf+" SHUF"
	if iw < 28 {
		wl, sl = G.Wave, G.Shuf
	}
	x = px + 1
	x = c.btn(x, y, wl, "wave", m.wv.on) + 1
	x = c.btn(x, y, sl, "shuffle", m.shuffle) + 1
	c.btn(x, y, c.repLabel(), "repeat", m.repeat > 0)
	y++
	if !oneRow {
		c.volume(px+1, y)
		y++
	}
	if queue {
		switch {
		case m.wv.on:
			info := fmt.Sprintf("%s WAVE +%d", G.Wave, len(m.queue)-m.qIdx-1)
			if m.wv.loading {
				info += " " + spinner()
			}
			info = trunc(info, iw-2)
			s.put(px+1, y, info, th.A, false)
			m.addNowLink(px+1, y, info, "playingQueue")
		case m.qName != "":
			xx := s.put(px+1, y, "Q//", c.deep, false)
			cnt := fmt.Sprintf(" %d/%d", m.qIdx+1, len(m.queue))
			name := trunc(m.qName, iw-6-len(cnt))
			xx = s.put(xx+1, y, name, c.dim, false)
			s.put(xx, y, cnt, lerp3(cyberBg, th.C, 0.8), false)
			m.addZone(px+1, y, xx-(px+1)+len(cnt), 1, "playingQueue", 0, "")
		}
		y++
	}

	// what is left: an oscilloscope and a memory dump
	end := py + ph
	if foot {
		end--
		c.colFoot(px, end, iw, "THM:"+th.Name, false)
		s.put(px, end, g.bl+g.hv, c.frame, false)
		s.put(px+iw-2, end, g.hv+g.br, c.frame, false)
	}
	if rest := end - y; rest >= 3 {
		y++
		wr := min(3, end-y)
		if end-y >= 6 {
			wr = min(4, (end-y)/2)
		}
		s.put(px+1, y, "OSC", th.B, true)
		s.put(px+4, y, "//", c.deep, false)
		c.wave(px+7, y, iw-9, wr, -1)
		y += wr
		for y++; y < end; y++ {
			c.hexLine(px+1, y, iw-3, y, !m.playing)
		}
	}
}

// teleLine: the readouts squeezed into one line (when there is no room beside the cover)
func (c *cyberCtx) teleLine(x, y, w int, reads []cyberRead) {
	s := c.s
	x1 := x + w
	for _, r := range reads {
		n := len(r.k) + 1 + len(r.v)
		if x+n > x1 {
			break
		}
		x = s.put(x, y, r.k, c.deep, false)
		x = s.put(x+1, y, r.v, c.dim, false) + 1
	}
}

// wave: a waveform w × h cells shaped by the spectrum. frac ≥ 0: the part
// before the position is lit and the playhead is marked (the karaoke seek bar);
// frac < 0: plain decoration.
func (c *cyberCtx) wave(x, y, w, h int, frac float64) {
	m, s := c.m, c.s
	if w < 2 || h < 1 {
		return
	}
	ph := 0.0
	if c.moving {
		ph = c.t
	}
	amp := func(u float64, j int) float64 { // 0…1 at u (0…1) of the width
		if !m.playing {
			return 0
		}
		f := u * (eqBars - 1)
		i := min(eqBars-1, int(f))
		v := m.eq[i]
		if i+1 < eqBars {
			k := f - float64(i)
			v = v*(1-k) + m.eq[i+1]*k
		}
		car := 0.35 + 0.65*math.Abs(math.Sin(float64(j)*0.83+ph*5.1+2.4*math.Sin(float64(j)*0.117+ph*1.3)))
		return cyberClamp01(v * car * 1.15)
	}
	head := -1
	if frac >= 0 {
		head = int(cyberClamp01(frac)*float64(w-1) + 0.5)
	}
	color := func(i int) [3]float64 {
		u := float64(i) / float64(max(1, w-1))
		switch {
		case frac < 0:
			return lerp3(lerp3(cyberBg, th.C, 0.75), th.A, u*0.6)
		case i == head:
			return cyberYellow
		case i < head:
			return lerp3(th.C, lerp3(th.A, th.B, u), 0.35+0.65*u/math.Max(0.05, frac))
		}
		return lerp3(cyberBg, th.C, 0.45)
	}
	if legacyConsole { // half-blocks: two levels per row
		for i := 0; i < w; i++ {
			ext := int(amp(float64(i)/float64(max(1, w-1)), i*2)*float64(h) + 0.5)
			lit := func(r int) bool {
				if ext == 0 {
					return r == h-1
				}
				return r >= h-ext && r < h+ext
			}
			for r := 0; r < h; r++ {
				t, b := lit(2*r), lit(2*r+1)
				switch {
				case i == head:
					s.set(x+i, y+r, '│', color(i))
				case t && b:
					s.set(x+i, y+r, '█', color(i))
				case t:
					s.set(x+i, y+r, '▀', color(i))
				case b:
					s.set(x+i, y+r, '▄', color(i))
				}
			}
		}
		return
	}
	// Braille: 2 × 4 dots per cell
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	R := 4 * h
	for i := 0; i < w; i++ {
		var cells [8]rune // up to 8 rows
		for dc := 0; dc < 2; dc++ {
			j := i*2 + dc
			ext := int(amp(float64(j)/float64(max(1, 2*w-1)), j)*float64(R/2) + 0.5)
			lo, hi := R/2-ext, R/2+ext-1
			if ext == 0 {
				lo, hi = R/2-1, R/2-1
			}
			for r := lo; r <= hi; r++ {
				if r >= 0 && r < R && r/4 < len(cells) {
					cells[r/4] |= bits[dc][r%4]
				}
			}
		}
		for r := 0; r < h && r < len(cells); r++ {
			switch {
			case i == head:
				s.set(x+i, y+r, '┃', color(i))
			case cells[r] != 0:
				s.set(x+i, y+r, 0x2800+cells[r], color(i))
			}
		}
	}
}

// ---------------- karaoke: decryption ----------------

func (c *cyberCtx) karaoke() {
	m, s, g, W, H := c.m, c.s, c.g, c.W, c.H
	m.addArea("vol", 0, 0, W, H)
	np := m.nowPlaying()
	var l *lyrics
	if np != nil {
		l = m.lyr[trackKey(*np)]
	}

	extra := ""
	if np != nil {
		extra = np.Display()
	}
	c.header(0, "DECRYPT", extra)

	wh := 2
	switch {
	case H >= 40:
		wh = 4
	case H >= 24:
		wh = 3
	}
	ctrlY := H - 3
	waveY := ctrlY - wh
	ly, lh := 1, waveY-1
	if lh >= 14 { // a tag line of its own above the lyrics
		ly, lh = 2, lh-1
	}

	// the small hologram in the corner, readouts under it
	cw := 12
	switch {
	case W >= 170:
		cw = 24
	case W >= 120:
		cw = 20
	case W >= 84:
		cw = 16
	}
	ch := min(cw/2, lh-2)
	cw = ch * 2
	rcw := cw + 3
	rx := W - rcw
	c.holoCover(rx+1, ly, cw, ch)
	c.brackets(rx+1, ly, cw, ch, lerp3(c.frame, cyberYellow, 0.25+0.5*c.kick))
	m.addZone(rx+1, ly, cw, ch, "cover", 0, "")

	lw := rx - 1
	dec := c.lyrics(0, ly, lw, lh, l)

	// tags: what is being decrypted and how
	if ly == 2 {
		x := s.put(1, 1, g.tl+g.hv, c.frame, false)
		x = s.put(x+1, 1, "LYRIC.STREAM", th.A, true)
		x = s.put(x, 1, "//", c.deep, false)
		mode := "SYNC"
		if l != nil && len(l.lines) > 0 && !l.synced {
			mode = strings.ToUpper(T("lyricsPlain"))
		}
		x = s.put(x, 1, trunc(mode, 20), c.dim, false)
		hint := "↑↓ " + T("lyrSizeHint") + fmt.Sprintf(" %d/%d", lyrSize(m.cfg), lyrSizes)
		hw := runewidth.StringWidth(hint)
		hx := W - 2 - hw - 3
		if hx > x+6 {
			c.leader(x+1, 1, hx-x-3, lerp3(cyberBg, c.frame, 0.5))
			s.put(hx, 1, hint, c.dim, false)
			s.put(W-4, 1, g.hv+g.tr, c.frame, false)
		}
	}
	// readouts under the cover
	ry := ly + ch + 1
	rows := []cyberRead{}
	if l != nil && len(l.lines) > 0 {
		cur := l.current(m.pos, m.dur)
		rows = append(rows, cyberRead{"LINE", fmt.Sprintf("%02d/%02d", max(0, cur)+1, len(l.lines)), 0})
		rows = append(rows, cyberRead{"DECR", fmt.Sprintf("%d%%", int(dec*100)), 0})
		mode := "LOCK"
		if !l.synced {
			mode = "EST"
		}
		rows = append(rows, cyberRead{"SYNC", mode, 0})
	}
	rows = append(rows, cyberRead{"SIZE", fmt.Sprintf("%d/%d", lyrSize(m.cfg), lyrSizes), 0},
		cyberRead{"KEY", fmt.Sprintf("%04X", cyberHash(len(m.queue), m.qIdx, 5)&0xFFFF), 0})
	rows = append(rows, c.reads()[:4]...)
	for i := 0; i < len(rows) && ry < ly+lh; i, ry = i+1, ry+1 {
		r := rows[i]
		s.put(rx, ry, r.k, c.deep, false)
		v := runewidth.Truncate(r.v, cw+2-len(r.k)-1, "")
		if n := cw + 2 - len(r.k) - len(v) - 2; n > 0 {
			s.fill(rx+len(r.k)+1, ry, n, "·", lerp3(cyberBg, c.deep, 0.7))
		}
		s.put(rx+cw+2-len(v), ry, v, c.dim, false)
	}

	// the wide waveform: also the seek bar
	frac := 0.0
	if m.dur > 0 && m.playing {
		frac = cyberClamp01(m.pos / m.dur)
	}
	c.wave(1, waveY, W-2, wh, frac)
	m.addZone(1, waveY, W-2, wh, "seek", 0, "")

	// controls
	x := s.put(1, ctrlY, fmtDur(m.pos), c.text, false)
	x = s.put(x, ctrlY, "/", c.deep, false)
	x = s.put(x, ctrlY, fmtDur(m.dur), c.dim, false) + 2
	x = c.btn(x, ctrlY, G.Prev, "prev", false) + 1
	x = c.btn(x, ctrlY, c.playGlyph(), "play", m.playing && !m.paused) + 1
	x = c.btn(x, ctrlY, G.Next, "next", false) + 1
	x = c.btn(x, ctrlY, "♥", "like", c.liked()) + 1
	x = c.btn(x, ctrlY, c.repLabel(), "repeat", m.repeat > 0)
	if W-1-18 >= x+2 {
		c.volume(W-1-18, ctrlY)
		if ly != 2 { // no tag line: the size hint goes here when it fits
			hint := "↑↓ " + T("lyrSizeHint")
			if hw := runewidth.StringWidth(hint); W-1-18-hw-2 >= x+2 {
				s.put(W-1-18-hw-2, ctrlY, hint, c.deep, false)
			}
		}
	}
	c.rowGlitch(ly, lh)

	l1, l2 := m.footerLines(1, H-2, H-1, W-1)
	s.put(0, H-2, "▌", cyberYellow, false)
	s.put(0, H-1, "▌", c.deep, false)
	s.blit(1, H-2, W-1, l1)
	s.blit(1, H-1, W-1, l2)
}

// lyrics draws the lyric stream into the area: lines that were sung struck dim
// above, the current one big with a glitch edge, the ones to come as noise that
// resolves into text as their time comes. Returns how far the next line is decrypted.
func (c *cyberCtx) lyrics(lx, ly, lw, lh int, l *lyrics) float64 {
	m, s := c.m, c.s
	np := m.nowPlaying()
	switch {
	case np == nil:
		c.lyricNote(lx, ly, lw, lh, "NO CARRIER", T("karaokeIdle"), c.dim)
		return 0
	case l == nil:
		c.lyricNote(lx, ly, lw, lh, "SCANNING", spinner()+" "+T("lyricsLoading"), th.A)
		return 0
	case len(l.lines) == 0:
		c.lyricNote(lx, ly, lw, lh, "NULL STREAM", T("lyricsNone"), cyberPink)
		return 0
	}
	n := len(l.lines)
	cur := l.current(m.pos, m.dur)
	ci := max(0, cur)
	size := lyrSize(m.cfg)
	txt := func(i int) string {
		if t := sanitize(strings.TrimSpace(l.lines[i].text)); t != "" {
			return t
		}
		return G.Note
	}
	until := func(i int) float64 { // seconds until line i is sung
		if l.synced {
			return l.lines[i].at - m.pos
		}
		if m.dur <= 0 {
			return float64(i-ci) * 4
		}
		return (float64(i) - m.pos/m.dur*float64(n)) * m.dur / float64(n)
	}
	solved := func(i int) float64 { return cyberClamp01(1 - (until(i)-0.25)/6.5) }
	tick := int(c.t * 7)

	tx := lx + 4 // 2 cells of address, a gap, then the text column
	tw := lw - 4

	// the current line
	curF := 1.0
	switch {
	case cur < 0:
		curF = solved(0)
	case l.synced && c.live:
		curF = cyberClamp01(0.4 + (m.pos-l.lines[ci].at)/0.5*0.6)
	}
	rs, _ := cyberScramble(txt(ci), ci, curF, tick)
	curS := string(rs)
	var block [][]cyberCell
	if size >= 3 {
		room, px := max(lh/2, min(lh-6, 16)), 10
		if size == 4 {
			room, px = lh-4, 14
		}
		block = c.bigBlock(curS, px, tw, room, cur < 0)
	}
	if block == nil {
		str := curS
		if size >= 2 && runewidth.StringWidth(str)*2 <= tw-4 {
			str = strings.Join(strings.Split(str, ""), " ")
		}
		str = runewidth.Truncate(str, tw-4, "…")
		row := cyberNewScr(tw, 1)
		col := lerp3(c.text, cyberWhite, 0.4)
		if cur < 0 {
			col = lerp3(th.C, th.A, 0.4)
		}
		row.put(0, 0, "▌", cyberPink, false)
		x := row.put(2, 0, str, col, true)
		row.put(x, 0, "▐", th.A, false)
		block = [][]cyberCell{row.cells}
	}
	gap := 0
	if size > 1 && lh >= 12 {
		gap = 1
	}
	top := ly + max(0, (lh-len(block))*2/5)
	for r, line := range block {
		if y := top + r; y < ly+lh {
			copy(s.cells[y*s.w+tx:y*s.w+tx+tw], line)
		}
	}
	s.put(lx+1, top, fmt.Sprintf("%02X", ci&0xFF), cyberYellow, true)

	// sung lines above
	for k, y := 1, top-1-gap; y >= ly && ci-k >= 0; k, y = k+1, y-1-gap {
		i := ci - k
		col := lerp3(cyberBg, c.dim, math.Max(0.3, 0.85-0.13*float64(k-1)))
		s.put(lx+1, y, fmt.Sprintf("%02X", i&0xFF), lerp3(cyberBg, c.deep, 0.9), false)
		s.putc(tx+2, y, trunc(txt(i), tw-3), cyberCell{fg: col, strike: !legacyConsole})
	}
	// lines to come below: noise that resolves
	next := 0.0
	for k, y := 1, top+len(block)+gap; y < ly+lh && ci+k < n; k, y = k+1, y+1+gap {
		i := ci + k
		f := solved(i)
		if k == 1 {
			next = f
		}
		rs, mask := cyberScramble(trunc(txt(i), tw-3), i, f, tick)
		fade := math.Max(0.3, 0.85-0.1*float64(k-1))
		s.put(lx+1, y, fmt.Sprintf("%02X", i&0xFF), lerp3(cyberBg, th.C, 0.5*fade+0.2), false)
		x := tx + 2
		for j, r := range rs {
			col := lerp3(cyberBg, th.C, 0.75*fade)
			if mask[j] {
				col = lerp3(cyberBg, c.text, fade)
			}
			x = s.put(x, y, string(r), col, false)
		}
	}
	if cur < 0 {
		return curF
	}
	return next
}

// lyricNote: nothing to decrypt — a tag, the reason and how to leave
func (c *cyberCtx) lyricNote(lx, ly, lw, lh int, tag, msg string, col [3]float64) {
	s := c.s
	// a field of faint noise behind
	tick := int(c.t * 3)
	for y := ly; y < ly+lh; y++ {
		for x := lx + 1; x < lx+lw-1; x++ {
			if cyberRnd(x, y, 21) < 0.035 {
				ch := cyberNoise[cyberHash(x, y, tick/(2+int(cyberHash(x, y, 2)%4)))%uint32(len(cyberNoise))]
				s.set(x, y, rune(ch), lerp3(cyberBg, c.deep, 0.5+0.5*cyberRnd(x, y, 4)))
			}
		}
	}
	mid := ly + lh/2 - 1
	center := func(y int, str string, cc [3]float64, bold bool) {
		str = runewidth.Truncate(str, lw-4, "…")
		w := runewidth.StringWidth(str)
		x := lx + (lw-w)/2
		for i := x - 1; i <= x+w; i++ { // clear the noise behind the text
			if cl := s.at(i, y); cl != nil {
				*cl = cyberCell{}
			}
		}
		s.put(x, y, str, cc, bold)
	}
	center(mid, "[ "+tag+" ]", col, true)
	center(mid+1, sanitize(msg), c.text, false)
	if mid+3 < ly+lh {
		center(mid+3, Tf("karaokeHint", keyLabel(bindings["karaoke"])), c.dim, false)
	}
}

// bigBlock rasterizes s with the system font into half-block cells (w wide,
// left aligned) with a chromatic split — a magenta ghost one sub-pixel to the
// left, an accent ghost to the right — and a ragged glitch edge.
// nil: no system font, or the text does not fit in room rows.
func (c *cyberCtx) bigBlock(str string, px, w, room int, dimmed bool) [][]cyberCell {
	if w < 16 || room < 4 {
		return nil
	}
	face := fitFace(str, px, w-4, room)
	if face == nil {
		return nil
	}
	main := lerp3(c.text, cyberWhite, 0.45)
	ghostA, ghostB := cyberPink, th.A
	if dimmed {
		main, ghostA, ghostB = lerp3(th.C, th.A, 0.35), cyberScale(cyberPink, 0.5), cyberScale(th.A, 0.5)
	}
	tick := int(c.t * 6)
	var out [][]cyberCell
	for _, br := range bigText(face, str, w-4) {
		b := br.alpha.Bounds()
		off := (b.Dx() - br.width) / 2 // where the text starts in the picture
		for r := 0; r < b.Dy()/2; r++ {
			ri := len(out)
			sh := 0
			if c.live && cyberRnd(tick, ri, 31) < 0.06 { // a torn row
				sh = int(cyberHash(tick, ri, 32)%5) - 2
			}
			al := func(j, y int) float64 {
				ix := j - 2 + off - sh
				if ix < 0 || ix >= b.Dx() || y < 0 || y >= b.Dy() {
					return 0
				}
				return float64(br.alpha.AlphaAt(ix, y).A) / 255
			}
			pxl := func(j, y int) ([3]float64, bool) {
				a := al(j, y)
				if a < 0.08 { // off the strokes: the faint ghosts of the split, one sub-pixel up and down
					switch {
					case al(j, y+1) > 0.5:
						return lerp3(cyberBg, ghostA, 0.5), true
					case al(j, y-1) > 0.5:
						return lerp3(cyberBg, ghostB, 0.5), true
					}
					return cyberBg, false
				}
				return lerp3(cyberBg, main, math.Min(1, a*1.5)), true
			}
			line := make([]cyberCell, w)
			for j := 1; j < w; j++ {
				t, ok1 := pxl(j, r*2)
				bt, ok2 := pxl(j, r*2+1)
				switch {
				case ok1 && ok2:
					line[j] = cyberCell{r: '▀', fg: t, bg: bt, hasBg: true}
				case ok1:
					line[j] = cyberCell{r: '▀', fg: t}
				case ok2:
					line[j] = cyberCell{r: '▄', fg: bt}
				}
			}
			// the glitch edge: a ragged bar on the left, a few shards after the text
			slow := tick / 3
			if v := cyberRnd(ri, slow, 41); v < 0.8 {
				col := cyberPink
				if v < 0.18 {
					col = cyberYellow
				}
				if dimmed {
					col = cyberScale(col, 0.45)
				}
				line[0] = cyberCell{r: c.g.noise[cyberHash(ri, slow, 42)%uint32(len(c.g.noise))], fg: col}
			}
			if ex := br.width + 4 + int(cyberHash(ri, slow, 43)%3); ex < w && cyberRnd(ri, slow, 44) < 0.4 {
				line[ex] = cyberCell{r: c.g.noise[cyberHash(ri, slow, 45)%uint32(len(c.g.noise))], fg: cyberScale(ghostB, 0.7)}
			}
			out = append(out, line)
		}
	}
	if len(out) > room {
		return nil
	}
	return out
}
