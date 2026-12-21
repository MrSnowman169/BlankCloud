package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// Style "zen" — ink & paper. No frames at all: one column in the middle of
// the screen. On top an ensō (a brush circle drawn with Braille dots) with the
// cover inside it, turning slowly and breathing with the music; under it the
// title, the artist, a hair-thin progress line with a single dot and tiny text
// controls. Below, the playlists as one short line of names and the tracks of
// the selected one, widely spaced. The focused list is the brighter one. A few
// petals drift down the margins; nothing blinks.

var zenBG = [3]float64{11, 14, 20}

// the effects clock starts with the program (a still picture in low-perf mode)
var zenT0 = time.Now()

// the cover and the ensō turn slower than m.angle: its steps are added up here
var zenSpin struct {
	ok              bool
	last, cov, ring float64
}

func zenTurn(angle float64) (cov, ring float64) {
	s := &zenSpin
	if !s.ok {
		s.ok, s.last, s.cov, s.ring = true, angle, angle, 2.25+angle*0.2
		return s.cov, s.ring
	}
	d := angle - s.last
	if d < -math.Pi {
		d += 2 * math.Pi
	} else if d > math.Pi {
		d -= 2 * math.Pi
	}
	s.last = angle
	s.cov = math.Mod(s.cov+d*0.3, 2*math.Pi)
	s.ring = math.Mod(s.ring+d*0.05, 2*math.Pi)
	return s.cov, s.ring
}

func zenInk(c [3]float64, s string) string {
	if s == "" {
		return ""
	}
	return "\x1b[38;2;" + rgbNums(c) + "m" + s + "\x1b[0m"
}

func zenBold(c [3]float64, s string) string {
	if s == "" {
		return ""
	}
	return "\x1b[1;38;2;" + rgbNums(c) + "m" + s + "\x1b[0m"
}

// zenHash: a fixed pseudo-random number 0…1 for the pair (i, k)
func zenHash(i, k int) float64 {
	x := uint32(i)*374761393 + uint32(k)*668265263 + 0x9E3779B9
	x = (x ^ (x >> 13)) * 1274126177
	x ^= x >> 16
	return float64(x%65536) / 65536
}

// ---------------- the screen: pieces of text at positions ----------------

type zenSeg struct {
	x, w int
	s    string
}

type zenView struct {
	m          *model
	W, H       int
	colX, colW int // the column everything sits in
	clrL, clrR int // petals stay left of clrL and right of clrR
	rows       [][]zenSeg
	t          float64 // seconds, for the effects (frozen in low-perf mode)
	lvl        float64 // loudness 0…1, smoothed
	dot        string  // the single dot of the lines

	cText, cDim, cDeep, cHi, cSoft, cFaint, cSeal [3]float64
}

func zenNew(m *model, W, H int) *zenView {
	z := &zenView{m: m, W: W, H: H, rows: make([][]zenSeg, H), dot: "●"}
	if legacyConsole {
		z.dot = "•"
	}
	z.colW = min(W-4, max(64, min(100, W/2)))
	z.colX = (W - z.colW) / 2
	z.clrL, z.clrR = z.colX-3, z.colX+z.colW+3
	z.t = 17
	if !lowPerfOn {
		z.t = time.Since(zenT0).Seconds()
	}
	if m.playing {
		for _, v := range m.eq {
			z.lvl += v / float64(len(m.eq))
		}
		z.lvl = math.Min(1, z.lvl*1.15)
	}
	z.cText, z.cDim, z.cDeep = mustHex(th.Text), mustHex(th.Dim), mustHex(th.Deep)
	z.cHi = lerp3(z.cText, [3]float64{255, 255, 255}, 0.55)
	z.cSoft = lerp3(z.cDim, z.cText, 0.4)
	z.cFaint = lerp3(z.cDeep, z.cDim, 0.55)
	z.cSeal = th.A
	return z
}

// put places an ANSI string so that its first cell is at (x, y)
func (z *zenView) put(x, y int, s string) {
	if y < 0 || y >= z.H || s == "" || x >= z.W {
		return
	}
	x = max(0, x)
	w := lipgloss.Width(s)
	if x+w > z.W {
		s = trunc2(s, z.W-x)
		w = lipgloss.Width(s)
	}
	if w > 0 {
		z.rows[y] = append(z.rows[y], zenSeg{x, w, s})
	}
}

// center places s in the middle of the window, returns its first column
func (z *zenView) center(y int, s string) int {
	x := max(0, (z.W-lipgloss.Width(s))/2)
	z.put(x, y, s)
	return x
}

func (z *zenView) render() string {
	petals := z.petals()
	var sb strings.Builder
	for y, segs := range z.rows {
		sort.SliceStable(segs, func(i, j int) bool { return segs[i].x < segs[j].x })
		cur := 0
		gap := func(to int) {
			for ; cur < to; cur++ {
				if p, ok := petals[y*z.W+cur]; ok {
					sb.WriteString(p)
				} else {
					sb.WriteByte(' ')
				}
			}
		}
		for _, s := range segs {
			if s.x < cur {
				continue // never draw over what is already there
			}
			gap(s.x)
			sb.WriteString(s.s)
			sb.WriteString("\x1b[0m")
			cur = s.x + s.w
		}
		last := cur
		for x := z.W - 1; x >= cur; x-- {
			if _, ok := petals[y*z.W+x]; ok {
				last = x + 1
				break
			}
		}
		gap(last)
		if y < z.H-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// petals: a few ink specks slowly falling down the margins, with sub-cell
// steps (one or two Braille dots each), fading in on top and out at the bottom
func (z *zenView) petals() map[int]string {
	lm, rm := max(0, z.clrL), max(0, z.W-z.clrR)
	if lm < 4 {
		lm = 0
	}
	if rm < 4 {
		rm = 0
	}
	if lm+rm == 0 {
		return nil
	}
	n := min(34, (lm+rm)*z.H/230)
	out := make(map[int]string, n)
	cycle := float64(z.H*4 + 14)
	for i := 0; i < n; i++ {
		x0, mw := 0, lm
		if zenHash(i, 1)*float64(lm+rm) >= float64(lm) {
			x0, mw = z.W-rm, rm
		}
		speed := 1.1 + 2.4*zenHash(i, 3)
		yd := math.Mod(zenHash(i, 4)*cycle+speed*z.t, cycle) - 7
		if yd < 0 || yd >= float64(z.H*4) {
			continue
		}
		sway := math.Sin(z.t*(0.2+0.35*zenHash(i, 5))+6.28*zenHash(i, 6)) * (1.5 + 3.5*zenHash(i, 7))
		xd := math.Max(0, math.Min(float64(mw*2-1), (0.06+0.88*zenHash(i, 2))*float64(mw*2)+sway))
		k := yd / float64(z.H*4)
		f := math.Min(1, math.Min(k/0.14, (1-k)/0.22))
		base := z.cDim
		if zenHash(i, 9) < 0.45 {
			base = lerp3(th.B, z.cDim, 0.35)
		}
		col := lerp3(zenBG, base, (0.3+0.5*zenHash(i, 8))*f)
		g := "·"
		if !legacyConsole {
			px, py := int(xd)%2, int(yd)%4
			bit := func(px, py int) rune {
				if px == 0 {
					return []rune{0x01, 0x02, 0x04, 0x40}[py]
				}
				return []rune{0x08, 0x10, 0x20, 0x80}[py]
			}
			r := bit(px, py)
			if zenHash(i, 10) > 0.55 && py < 3 { // a bigger petal: two dots
				r |= bit(1-px, py+1)
			}
			g = string(rune(0x2800) + r)
		}
		out[(int(yd)/4)*z.W+x0+int(xd)/2] = zenInk(col, g)
	}
	return out
}

// ---------------- the ensō ----------------

// zenEnso draws a brush circle into cols × rows cells (cols = 2 × rows) with
// the cover as a round picture inside it (c == nil: the circle alone; ring ==
// false: the picture alone). The stroke starts thick, thins out and dries up
// towards its end; lvl (0…1) makes it swell. Returns the lines and the size of
// the picture in cells (it sits in the middle).
func zenEnso(c *Cover, cols, rows int, ring bool, covAng, ringAng, lvl float64, art int, inkA, inkB [3]float64) (lines []string, cw, ch int) {
	sx, sy := 2, 4 // sub-pixels of a cell: Braille dots
	if legacyConsole {
		sx, sy = 1, 2 // half-blocks
	}
	gw, gh := float64(cols*sx), float64(rows*sy)
	sub := 2 / gh
	geom := func(lvl float64) (wMax, Rm float64) { // the widest part of the stroke, its mean radius
		wMax = math.Max(2.3*sub, 0.15*(0.8+0.4*lvl))
		return wMax, (1 - wMax/2 - 0.6*sub) * (0.95 + 0.05*lvl)
	}
	wMax, Rm := geom(lvl)
	wMin := math.Max(1.05*sub, 0.04)
	const L = 2 * math.Pi * 0.935
	rc := 0.98
	if ring { // the picture keeps its size while the stroke breathes
		w0, r0 := geom(0)
		w1, r1 := geom(1)
		rc = math.Min(r0-w0/2, r1-w1/2) - math.Max(0.07, 1.15/float64(rows))
	}
	if c == nil {
		rc = 0
	}
	stroke := func(u, v float64) bool {
		d := math.Hypot(u, v)
		if d > 1 || d < Rm-wMax {
			return false
		}
		a := math.Mod(math.Atan2(v, u)-ringAng+4*math.Pi, 2*math.Pi)
		if a > L {
			return false
		}
		k := a / L
		w := wMax - (wMax-wMin)*math.Pow(k, 0.85)
		w *= 1 + 0.1*math.Sin(a*2.3+0.7) + 0.22*math.Exp(-a*a/0.06)
		if a < 0.1 {
			w *= 0.45 + 0.55*a/0.1
		}
		if L-a < 0.25 {
			w = math.Max(sub, w*(L-a)/0.25)
		}
		e := d - (Rm*(1-0.045*k) + 0.012*math.Sin(a*3+2))
		if math.Abs(e) > w/2 {
			return false
		}
		// the brush runs dry: lane after lane ends, a few specks remain
		lane := int(math.Floor(e/sub + 0.5))
		if lane != 0 && k > 0.5+0.5*zenHash(lane+64, 7) {
			return zenHash(lane*31+int(a*11), 3) < 0.2
		}
		return true
	}
	cos, sin := math.Cos(covAng), math.Sin(covAng)
	texel := func(u, v float64) (col [3]float64, ok bool) {
		d := math.Hypot(u, v)
		if c == nil || d > rc {
			return col, false
		}
		tu, tv := (u*cos+v*sin)/rc, (-u*sin+v*cos)/rc
		n := c.n
		p := c.px[max(0, min(n-1, int((tv+1)/2*float64(n-1)+0.5)))*n+max(0, min(n-1, int((tu+1)/2*float64(n-1)+0.5)))]
		k := 1 - 0.3*math.Pow(d/rc, 5)
		return [3]float64{float64(p[0]) * k, float64(p[1]) * k, float64(p[2]) * k}, true
	}
	for y := 0; y < rows; y++ {
		var sb strings.Builder
		for x := 0; x < cols; x++ {
			u := (float64(x)+0.5)/float64(cols)*2 - 1
			// the picture
			if art == 0 {
				if col, ok := texel(u, (float64(y)+0.5)/float64(rows)*2-1); ok {
					lum := (0.3*col[0] + 0.59*col[1] + 0.11*col[2]) / 255
					if mx := math.Max(col[0], math.Max(col[1], col[2])); mx > 0 {
						f := math.Min(255/mx, 1.8)
						col = [3]float64{col[0] * f, col[1] * f, col[2] * f}
					}
					sb.WriteString("\x1b[0;38;2;" + rgbNums(col) + "m" + string(ramp[min(len(ramp)-1, 1+int(lum*float64(len(ramp)-1)))]))
					continue
				}
			} else {
				c1, ok1 := texel(u, (float64(y*2)+0.5)/float64(rows*2)*2-1)
				c2, ok2 := texel(u, (float64(y*2)+1.5)/float64(rows*2)*2-1)
				switch {
				case ok1 && ok2:
					sb.WriteString("\x1b[0;38;2;" + rgbNums(c1) + ";48;2;" + rgbNums(c2) + "m▀")
					continue
				case ok1:
					sb.WriteString("\x1b[0;38;2;" + rgbNums(c1) + "m▀")
					continue
				case ok2:
					sb.WriteString("\x1b[0;38;2;" + rgbNums(c2) + "m▄")
					continue
				}
			}
			// the stroke
			bits := 0
			if ring {
				for j := 0; j < sy; j++ {
					for i := 0; i < sx; i++ {
						if stroke((float64(x*sx+i)+0.5)/gw*2-1, (float64(y*sy+j)+0.5)/gh*2-1) {
							bits |= 1 << (j*sx + i)
						}
					}
				}
			}
			if bits == 0 {
				sb.WriteString("\x1b[0m ")
				continue
			}
			a := math.Mod(math.Atan2((float64(y)+0.5)/float64(rows)*2-1, u)-ringAng+4*math.Pi, 2*math.Pi)
			col := lerp3(zenBG, lerp3(inkA, inkB, math.Pow(math.Min(1, a/L), 1.3)), 0.6+0.4*lvl)
			g := ""
			if legacyConsole {
				g = []string{"", "▀", "▄", "█"}[bits]
			} else {
				r := rune(0x2800)
				for j := 0; j < 4; j++ {
					if bits&(1<<(j*2)) != 0 {
						r |= []rune{0x01, 0x02, 0x04, 0x40}[j]
					}
					if bits&(1<<(j*2+1)) != 0 {
						r |= []rune{0x08, 0x10, 0x20, 0x80}[j]
					}
				}
				g = string(r)
			}
			sb.WriteString("\x1b[0;38;2;" + rgbNums(col) + "m" + g)
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	if c == nil {
		return lines, cols, rows
	}
	cw = max(2, min(cols, 2*int(rc*float64(cols)/2+0.5)))
	ch = max(1, min(rows, int(rc*float64(rows)+0.5)))
	return lines, cw, ch
}

// enso places the circle with the playing cover, its top left cell at (x, y);
// the picture is the click zone id (act for "btn")
func (z *zenView) enso(x, y, rows int, ring bool, id, act string) {
	m := z.m
	cov, ringAng := zenTurn(m.angle)
	breath := z.lvl
	if m.playing && !m.paused && !lowPerfOn {
		breath = math.Min(1, math.Max(0, z.lvl*0.85+0.15*(0.5+0.5*math.Sin(z.t*0.9))))
	}
	c := m.cover
	if ring && rows < 6 {
		c = nil // too small for a picture: the circle alone
	}
	lines, cw, ch := zenEnso(c, rows*2, rows, ring, cov, ringAng, breath, m.artMode,
		lerp3(z.cHi, z.cSeal, 0.12), lerp3(z.cDim, z.cDeep, 0.25))
	for i, l := range lines {
		z.put(x, y+i, l)
	}
	m.addZone(x+(rows*2-cw)/2, y+(rows-ch)/2, cw, ch, id, 0, act)
}

// ---------------- now playing ----------------

func (z *zenView) titleArtist() (title, artist, src string, t *Track) {
	t = z.m.nowPlaying()
	if t == nil {
		return T("silence"), T("hintSearch"), "", nil
	}
	src = map[string]string{"yt": "yt", "sc": "sc", "sp": "sp"}[t.Source]
	return t.Title, t.Artist, src, t
}

// nowText: the title and the artist on two rows; centered in w cells from x, or
// flush left
func (z *zenView) nowText(x, y, w int, centered bool) {
	title, artist, src, t := z.titleArtist()
	at := func(s string, sw int) int {
		if centered {
			return x + max(0, (w-sw)/2)
		}
		return x
	}
	ts := trunc(title, w)
	tc := z.cHi
	if t == nil || z.m.paused {
		tc = z.cText
	}
	tx := at(ts, runewidth.StringWidth(ts))
	z.put(tx, y, zenBold(tc, ts))
	tail := ""
	if src != "" {
		tail = "  " + src
	}
	as := trunc(artist, w-len(tail))
	aw := runewidth.StringWidth(as)
	ax := at(as, aw+len(tail))
	if t != nil { // the title shows it in its list, the artist opens the artist's page
		z.m.addNowLink(tx, y, ts, "song")
		z.m.addNowLink(ax, y+1, as, "artist")
		z.m.addNowLink(ax+aw+2, y+1, src, "song")
	}
	ac := z.cSoft
	if t == nil {
		ac = z.cDim
	}
	z.put(ax, y+1, zenInk(ac, as)+zenInk(z.cFaint, tail))
}

// progress: a hair line with one dot, the times at its ends (click to seek)
func (z *zenView) progress(x, y, w int) {
	m := z.m
	tpos, tdur := fmtDur(m.pos), fmtDur(m.dur)
	lw, rw := runewidth.StringWidth(tpos), runewidth.StringWidth(tdur)
	pw := max(5, w-lw-rw-4)
	frac := 0.0
	if m.dur > 0 {
		frac = math.Max(0, math.Min(1, m.pos/m.dur))
	}
	fill := int(frac * float64(pw))
	var sb strings.Builder
	for i := 0; i < fill; i++ {
		k := float64(i+1) / float64(fill)
		sb.WriteString("\x1b[38;2;" + rgbNums(lerp3(z.cFaint, z.cSoft, k*k)) + "m─")
	}
	knob := z.cSeal
	if m.buffering && !lowPerfOn { // loading: the dot breathes
		knob = lerp3(zenBG, knob, 0.55+0.45*math.Sin(z.t*2.2))
	} else if m.nowPlaying() == nil {
		knob = z.cDim
	}
	sb.WriteString("\x1b[38;2;" + rgbNums(knob) + "m" + z.dot)
	if pw > fill {
		sb.WriteString("\x1b[38;2;" + rgbNums(lerp3(zenBG, z.cDeep, 0.85)) + "m" + strings.Repeat("─", pw-fill))
	}
	sb.WriteString("\x1b[0m")
	z.put(x, y, zenInk(z.cSoft, tpos))
	z.put(x+lw+2, y, sb.String())
	z.put(x+lw+2+pw+1+2, y, zenInk(z.cFaint, tdur))
	m.addZone(x+lw+2, y, pw+1, 1, "seek", 0, "")
}

func (z *zenView) liked() bool {
	np := z.m.nowPlaying()
	if np == nil || len(z.m.lib.Playlists) == 0 {
		return false
	}
	for _, t := range z.m.lib.Playlists[0].Tracks {
		if trackKey(t) == trackKey(*np) {
			return true
		}
	}
	return false
}

// controls: tiny text buttons and the volume line, centered in w cells from x
func (z *zenView) controls(x, y, w int) {
	m := z.m
	pp := G.Play
	if m.playing && !m.paused {
		pp = G.Pause
	}
	type item struct {
		long, short, act string
		col              [3]float64
		bold             bool
	}
	onOff := func(on bool) [3]float64 {
		if on {
			return z.cHi
		}
		return z.cDim
	}
	heart := z.cDim
	if z.liked() {
		heart = z.cSeal
	}
	rep := [][2]string{{"repeat", "rep"}, {"repeat all", "rep all"}, {"repeat one", "rep one"}, {"similar", "sim"}}[m.repeat%4]
	items := []item{
		{G.Prev, G.Prev, "prev", z.cSoft, false},
		{pp, pp, "play", z.cHi, false},
		{G.Next, G.Next, "next", z.cSoft, false},
		{"♥", "♥", "like", heart, false},
		{"wave", "wave", "wave", onOff(m.wv.on), m.wv.on},
		{"shuffle", "shuf", "shuffle", onOff(m.shuffle), m.shuffle},
		{rep[0], rep[1], "repeat", onOff(m.repeat > 0), m.repeat > 0},
	}
	volS := strconv.Itoa(m.vol)
	total := func(sep int, short bool) int {
		n := 10 + 1 + len(volS)
		for _, it := range items {
			l := it.long
			if short {
				l = it.short
			}
			n += runewidth.StringWidth(l) + sep
		}
		return n
	}
	sep, short := 1, true
	for _, try := range []struct {
		sep   int
		short bool
	}{{4, false}, {3, false}, {2, false}, {2, true}} {
		if total(try.sep, try.short) <= w {
			sep, short = try.sep, try.short
			break
		}
	}
	cx := x + max(0, (w-total(sep, short))/2)
	for _, it := range items {
		l := it.long
		if short {
			l = it.short
		}
		lw := runewidth.StringWidth(l)
		if it.bold {
			z.put(cx, y, zenBold(it.col, l))
		} else {
			z.put(cx, y, zenInk(it.col, l))
		}
		m.addZone(cx, y, lw, 1, "btn", 0, it.act)
		cx += lw + sep
	}
	// volume: ten cells of hair line, the dot where the level is
	vb := (m.vol*10 + 100) / 200
	var sb strings.Builder
	for i := 0; i < 10; i++ {
		switch {
		case i == vb-1:
			sb.WriteString("\x1b[38;2;" + rgbNums(z.cSoft) + "m" + z.dot)
		case i < vb:
			sb.WriteString("\x1b[38;2;" + rgbNums(z.cFaint) + "m─")
		default:
			sb.WriteString("\x1b[38;2;" + rgbNums(lerp3(zenBG, z.cDeep, 0.85)) + "m─")
		}
	}
	sb.WriteString("\x1b[0m")
	z.put(cx, y, sb.String())
	z.put(cx+11, y, zenInk(z.cFaint, volS))
	m.addZone(cx, y, 10, 1, "vol", 0, "")
}

// nowCompact: the small form — a round picture on the left, the title, the
// artist and the progress line next to it, the controls below. 4 rows from y.
func (z *zenView) nowCompact(y int) {
	z.enso(z.colX, y, 3, false, "cover", "")
	z.nowText(z.colX+8, y, z.colW-8, false)
	z.progress(z.colX+8, y+2, z.colW-8)
	z.controls(z.colX, y+3, z.colW)
}

// ---------------- the playlists: one line of names ----------------

func (z *zenView) playlists(y int, under bool) {
	m := z.m
	ls := m.lists()
	n := len(ls)
	if n == 0 {
		return
	}
	if m.plCur >= n {
		m.plCur = n - 1
	}
	const sep = 3
	maxW := min(z.W-4, z.colW+16) - 4 // the arrows at the ends
	name := func(i int) string {
		if m.isSearch(ls[i]) {
			return G.Search + " " + trunc(ls[i].Name, 24)
		}
		return trunc(ls[i].Name, 24)
	}
	width := func(i int) int {
		w := runewidth.StringWidth(name(i))
		if i == m.plCur {
			w += 1 + len(strconv.Itoa(len(ls[i].Tracks)))
		}
		return w
	}
	own := m.ownCount()
	gap := func(i int) int { // before list i: the recommendations stand apart, after a dot
		if i == own {
			return sep + 4
		}
		return sep
	}
	fit := func(off int) (last, total int) {
		last, total = off, width(off)
		for i := off + 1; i < n && total+gap(i)+width(i) <= maxW; i++ {
			last, total = i, total+gap(i)+width(i)
		}
		return
	}
	off := max(0, min(n-1, m.plOff))
	if m.plCur < off {
		off = m.plCur
	}
	last, total := fit(off)
	for m.plCur > last && off < m.plCur {
		off++
		last, total = fit(off)
	}
	for off > 0 { // room left at the end: show more of the beginning
		l2, t2 := fit(off - 1)
		if l2 < last {
			break
		}
		off, last, total = off-1, l2, t2
	}
	m.plOff = off
	focused := m.focus == 0 && m.input != inAddTo
	x := (z.W - total) / 2
	h := 1
	if under {
		h = 2
	}
	if off > 0 {
		z.put(x-3, y, zenInk(z.cDim, "‹"))
		m.addZone(max(0, x-4), y, 3, 1, "pl", off-1, "")
	}
	for i := off; i <= last; i++ {
		if i == own && i > off {
			z.put(x, y, zenInk(z.cFaint, "·"))
			x += 4
		}
		s := name(i)
		sw := runewidth.StringWidth(s)
		m.addZone(max(0, x-1), y, min(z.W-max(0, x-1), width(i)+2), h, "pl", i, "")
		switch {
		case i == m.plCur:
			col, line := z.cText, z.cDim
			if focused {
				col, line = z.cHi, z.cSeal
			}
			if under {
				z.put(x, y, zenBold(col, s))
				g := "▔"
				if legacyConsole {
					g = "─"
				}
				z.put(x, y+1, zenInk(line, strings.Repeat(g, sw)))
			} else {
				z.put(x, y, "\x1b[1;4;38;2;"+rgbNums(col)+"m"+s+"\x1b[0m")
			}
			z.put(x+sw+1, y, zenInk(z.cFaint, strconv.Itoa(len(ls[i].Tracks))))
		case m.isRec(ls[i]):
			z.put(x, y, zenInk(z.cSeal, s))
		case focused:
			z.put(x, y, zenInk(z.cSoft, s))
		default:
			z.put(x, y, zenInk(lerp3(z.cDeep, z.cDim, 0.75), s))
		}
		x += width(i) + sep
	}
	if last < n-1 {
		z.put(x-sep+2, y, zenInk(z.cDim, "›"))
		m.addZone(x-sep+1, y, min(3, z.W-(x-sep+1)), 1, "pl", last+1, "")
	}
}

// ---------------- the tracks ----------------

// zenSub: what stands after the title of a row (the artist, or what the row opens)
func zenSub(t Track, pl *Playlist) string {
	switch {
	case t.Kind == "artist":
		return T("kindArtist")
	case t.Kind == "album" && t.Info != "" && strings.HasSuffix(pl.Name, " · "+T("kindArtist")):
		return T("kindAlbum") + " · " + t.Info
	case t.Kind == "album":
		s := T("kindAlbum")
		if t.Artist != "" {
			s += " · " + t.Artist
		}
		if t.Info != "" {
			s += " · " + t.Info
		}
		return s
	case t.Kind == "playlist" && t.Artist != "":
		return T("kindPlaylist") + " · " + t.Artist
	case t.Kind == "playlist":
		return T("kindPlaylist")
	}
	return t.Artist
}

// listHead: the picture, the name and a line about an opened album / artist /
// playlist; returns how many rows it took
func (z *zenView) listHead(pl *Playlist, x, y, w int) int {
	m := z.m
	const ph = 4
	lines, _, _ := zenEnso(m.listArt[pl.Cover], ph*2, ph, false, 0, 0, 0, 1, z.cDim, z.cDeep)
	if m.listArt[pl.Cover] == nil { // still loading / no picture: an empty circle
		lines, _, _ = zenEnso(nil, ph*2, ph, true, 0, 2.25, 0.4, 1, z.cDim, z.cDeep)
	}
	for i, l := range lines {
		z.put(x+2, y+i, l)
	}
	songs, releases := 0, 0
	for _, t := range pl.Tracks {
		switch t.Kind {
		case "":
			songs++
		case "album":
			releases++
		}
	}
	count := Tf("nTracks", strconv.Itoa(songs))
	if pl.Kind == "artist" {
		count = Tf("nReleases", strconv.Itoa(releases))
	}
	kind := map[string]string{"artist": "kindArtist", "album": "kindAlbum", "playlist": "kindPlaylist"}[pl.Kind]
	tx, tw := x+2+ph*2+3, w-2-ph*2-3
	z.put(tx, y, zenInk(z.cDim, trunc(T(kind)+"  ·  "+count, tw)))
	z.put(tx, y+1, zenBold(z.cHi, trunc(strings.TrimSuffix(pl.Name, " · "+T("kindArtist")), tw)))
	z.put(tx, y+2, zenInk(z.cSoft, trunc(pl.Info, tw)))
	if len(m.back) > 0 {
		z.put(tx, y+3, zenInk(z.cFaint, trunc("esc  "+T("back"), tw)))
	}
	return ph + 1
}

// tracks draws the list of the selected playlist into w × rows cells at (x, y),
// every track followed by gap empty rows; also the "add to playlist" picker
// and the hints of an empty list
func (z *zenView) tracks(x, y, w, rows, gap, noteY int) {
	m := z.m
	focused := m.focus == 1
	mark := func(sel bool) string {
		switch {
		case sel && focused:
			return zenInk(z.cSeal, "•")
		case sel:
			return zenInk(z.cDim, "·")
		}
		return ""
	}
	if m.input == inAddTo {
		hint := trunc(strings.TrimSpace(T("addToHint")), w)
		z.put(x+max(0, (w-runewidth.StringWidth(hint))/2), y, zenInk(z.cDim, hint))
		top := 2
		if acts := m.pickActs(); len(acts) > 0 { // delete / move instead of copy: plain words
			const sep = 4
			total := -sep
			for _, a := range acts {
				total += runewidth.StringWidth(a.label) + sep
			}
			ax := x + max(0, (w-total)/2)
			for _, a := range acts {
				aw := runewidth.StringWidth(a.label)
				if a.on {
					z.put(ax, y+1, "\x1b[1;4;38;2;"+rgbNums(z.cHi)+"m"+a.label+"\x1b[0m")
				} else {
					z.put(ax, y+1, zenInk(z.cSoft, a.label))
				}
				m.addZone(ax-1, y+1, aw+2, 1, "pickAct", 0, a.id)
				ax += aw + sep
			}
			top = 3
		}
		n := len(m.lib.Playlists)
		vis := max(1, rows-top)
		off := max(0, min(n-vis, m.pickCur-vis/2))
		for i := off; i < n && i-off < vis; i++ {
			ry := y + top + i - off
			name := trunc(m.lib.Playlists[i].Name, w-4)
			m.addZone(x, ry, w, 1, "pick", i, "")
			if i == m.pickCur {
				z.put(x, ry, zenInk(z.cSeal, "•"))
				z.put(x+2, ry, zenBold(z.cHi, name))
			} else {
				z.put(x+2, ry, zenInk(z.cSoft, name))
			}
		}
		return
	}
	pl := m.curList()
	if pl == nil {
		return
	}
	if pl.Kind != "" && rows >= 11 && w >= 40 {
		h := z.listHead(pl, x, y, w)
		y, rows = y+h, rows-h
	}
	if len(pl.Tracks) == 0 {
		for i, k := range []string{"empty1", "empty2", "empty3"} {
			s := trunc(strings.TrimSpace(T(k)), w)
			if ry := y + 1 + i*(1+gap); ry < y+rows {
				z.put(x+max(0, (w-runewidth.StringWidth(s))/2), ry, zenInk(z.cDim, s))
			}
		}
		return
	}
	step := 1 + gap
	vis := max(1, (rows+gap)/step)
	m.trOff = scroll(m.trCur, m.trOff, vis)
	np := m.nowPlaying()
	cTitle, cSub := z.cText, z.cDim
	if !focused {
		cTitle, cSub = lerp3(z.cDim, z.cText, 0.15), z.cFaint
	}
	for i := m.trOff; i < len(pl.Tracks) && i-m.trOff < vis; i++ {
		t := pl.Tracks[i]
		ry := y + (i-m.trOff)*step
		if t.Kind == "head" { // section title of an artist page
			s := trunc(strings.ToUpper(sanitize(t.Title)), w-6)
			z.put(x+2, ry, zenInk(lerp3(z.cDim, th.B, 0.35), s))
			if rest := w - 2 - runewidth.StringWidth(s) - 2; rest > 0 {
				z.put(x+2+runewidth.StringWidth(s)+2, ry, zenInk(lerp3(zenBG, z.cDeep, 0.8), strings.Repeat("─", rest)))
			}
			continue
		}
		m.addZone(x, ry, w, min(step, y+rows-ry), "tr", i, "")
		playing := np != nil && trackKey(*np) == trackKey(t) && m.qName == pl.Name
		sel := i == m.trCur
		title := t.Title
		if title == "" {
			title = t.URL
		}
		dur := ""
		if t.Duration > 0 {
			dur = fmtDurShort(t.Duration)
		}
		avail := w - 2 - 7
		ts := trunc(title, avail)
		tw := runewidth.StringWidth(ts)
		ct, cs := cTitle, cSub
		switch {
		case sel && focused:
			ct, cs = z.cHi, z.cSoft
		case sel:
			ct, cs = z.cText, z.cDim
		}
		switch {
		case playing:
			pc := mustHex(th.Play)
			if !focused && !sel {
				pc = lerp3(zenBG, pc, 0.7)
			}
			z.put(x, ry, zenInk(pc, G.Note))
			if !sel {
				ct = lerp3(ct, pc, 0.6)
			}
		default:
			z.put(x, ry, mark(sel))
		}
		if sel {
			z.put(x+2, ry, zenBold(ct, ts))
		} else {
			z.put(x+2, ry, zenInk(ct, ts))
		}
		if sub := zenSub(t, pl); sub != "" && avail-tw-2 >= 5 {
			z.put(x+2+tw+2, ry, zenInk(cs, trunc(sub, avail-tw-2)))
		}
		z.put(x+w-len(dur), ry, zenInk(cs, dur))
	}
	// where we are in the list, quietly, at its right edge
	if n := len(pl.Tracks); n > vis || listDur(pl.Tracks) != "" {
		s := fmt.Sprintf("%d / %d", min(n, m.trCur+1), n)
		if d := listDur(pl.Tracks); d != "" {
			s += "  ·  " + d
		}
		z.put(x+w-len(s), noteY, zenInk(lerp3(zenBG, cSub, 0.8), s))
	}
}

// ---------------- the two service rows ----------------

// status: the prompt being typed, or the busy / status message, or (when
// there is nothing to say) the quiet line idle
func (z *zenView) status(y int, idle string) {
	m := z.m
	if z.prompt(y) {
		return
	}
	if m.input != inNone && m.input != inAddTo { // a prompt this style does not know: the common one
		pw := min(z.W-2, max(z.colW, 104))
		x := (z.W - pw) / 2
		n := len(m.zones)
		const off = 1 << 20 // the row of the legacy key hints: not drawn here
		l1, _ := m.footerLines(x, y, off, pw)
		keep := m.zones[:n]
		for _, zn := range m.zones[n:] {
			if zn.y0 == y {
				keep = append(keep, zn)
			}
		}
		m.zones = keep
		z.put(x, y, l1)
		return
	}
	switch {
	case m.downloads.working(): // the downloads; a click opens the queue
		s := trunc(m.downloads.summary(z.W-4), z.W-4)
		x := (z.W - runewidth.StringWidth(s)) / 2
		z.put(x, y, zenInk(z.cText, s))
		m.addZone(x, y, runewidth.StringWidth(s), 1, "downloadQueue", 0, "")
	case m.busy != "":
		k := 0.75
		if !lowPerfOn {
			k = 0.6 + 0.4*math.Sin(z.t*2)
		}
		s := trunc(m.busy, z.W-6)
		x := max(0, (z.W-runewidth.StringWidth(s)-2)/2)
		z.put(x, y, zenInk(lerp3(zenBG, z.cSeal, k), z.dot))
		z.put(x+2, y, zenInk(z.cText, s))
	case m.status != "" && time.Since(m.statusAt) < 6*time.Second:
		k := 1.0
		if age := time.Since(m.statusAt).Seconds(); age > 4.5 && !lowPerfOn {
			k = math.Max(0, 1-(age-4.5)/1.5) // dries out
		}
		z.center(y, zenInk(lerp3(zenBG, z.cText, 0.2+0.8*k), trunc(m.status, z.W-4)))
	default:
		s := trunc(idle, z.W-4)
		x := z.center(y, zenInk(z.cFaint, s))
		if idle != "" && idle == z.queueNote() { // "♫ playlist 3/12": a click shows the queue
			m.addNowLink(x, y, s, "playingQueue")
		}
	}
}

// prompt draws the line being typed (search / import / new playlist / rename)
// or the question (confirm) in ink; false = nothing of that is open
func (z *zenView) prompt(y int) bool {
	m := z.m
	label, hint := "", ""
	switch m.input {
	case inSearch:
		label, hint = G.Search+" "+strings.ToLower(T("fSearch")), searchHint(m.searchSrc, m.buf)
	case inImport:
		label, hint = strings.ToLower(T("fImport")), T("fImportHint")
	case inNewPl:
		label = strings.ToLower(T("fNewPl"))
	case inRename:
		label, hint = strings.ToLower(T("fRename")), T("fRenameHint")
	case inConfirm:
		yes, no := strings.ToLower(T("yes")), strings.ToLower(T("no"))
		yw, nw := runewidth.StringWidth(yes), runewidth.StringWidth(no)
		q := trunc(G.Err+" "+m.buf, z.W-4-yw-nw-7)
		qw := runewidth.StringWidth(q)
		x := max(0, (z.W-qw-yw-nw-7)/2)
		z.put(x, y, zenInk(z.cText, q))
		z.put(x+qw+4, y, "\x1b[1;4;38;2;"+rgbNums(z.cHi)+"m"+yes+"\x1b[0m")
		m.addZone(x+qw+3, y, yw+2, 1, "btn", 0, "y")
		z.put(x+qw+4+yw+3, y, zenInk(z.cDim, no))
		m.addZone(x+qw+4+yw+2, y, nw+2, 1, "btn", 0, "esc")
		return true
	default:
		return false
	}
	pw := min(z.W-4, max(z.colW, 100))
	x := (z.W - pw) / 2
	end := x + pw
	z.put(x, y, zenInk(z.cSeal, label))
	x += runewidth.StringWidth(label) + 2
	if m.input == inSearch { // where to search: plain words, the chosen one bright
		for _, id := range searchSources {
			l := strings.ToLower(srcLabel[id])
			if m.searchSrc == id {
				z.put(x, y, "\x1b[1;4;38;2;"+rgbNums(z.cHi)+"m"+l+"\x1b[0m")
			} else {
				z.put(x, y, zenInk(z.cDim, l))
			}
			m.addZone(x-1, y, len(l)+2, 1, "btn", 0, "src:"+id)
			x += len(l) + 2
		}
		x++
	}
	// the text: when it is longer than the room, its end stays in sight
	buf := sanitize(m.buf)
	if strings.HasSuffix(m.buf, " ") {
		buf += " "
	}
	room := end - x - 1
	if runewidth.StringWidth(buf) > room {
		rs := []rune(buf)
		for len(rs) > 0 && runewidth.StringWidth(string(rs)) > room-1 {
			rs = rs[1:]
		}
		buf = "…" + string(rs)
	}
	z.put(x, y, zenInk(z.cHi, buf))
	x += runewidth.StringWidth(buf)
	caret := "▏"
	if legacyConsole {
		caret = "_"
	}
	z.put(x, y, zenInk(z.cSeal, caret)) // still: nothing blinks here
	if hint = strings.TrimSpace(hint); hint != "" && end-x-4 >= 12 {
		z.put(x+4, y, zenInk(z.cFaint, trunc(hint, end-x-4)))
	}
	return true
}

// queueNote: what plays from where — the quiet line of the main screen
func (z *zenView) queueNote() string {
	m := z.m
	switch {
	case m.wv.on:
		return fmt.Sprintf("%s wave  ·  +%d", G.Wave, len(m.queue)-m.qIdx-1)
	case m.qName != "" && m.playing:
		return fmt.Sprintf("%s  %s  ·  %d / %d", G.Note, sanitize(m.qName), m.qIdx+1, len(m.queue))
	}
	return ""
}

// hints: the keys as plain small text (clickable, like the legacy key row);
// what does not fit is left out, the least needed first
func (z *zenView) hints(y int) {
	m := z.m
	keys := [][2]string{{"play", "play"}, {"wave", "wave"}, {"search", "search"}, {"download", T("dl.button")}, {"sendDownloads", T("dl.phone")}, {"import", "import"}, {"newPl", "new"},
		{"like", "♥"}, {"add", "add"}, {"theme", "theme"}, {"settings", "settings"}, {"help", "help"}, {"quit", "quit"}}
	width := func(sep int) int {
		n := -sep
		for _, k := range keys {
			n += sep + runewidth.StringWidth(strings.ToLower(keyShort(k[0]))) + 1 + runewidth.StringWidth(k[1])
		}
		return n
	}
	sep := 3
	if width(sep) > z.W-2 {
		sep = 2
	}
	for _, drop := range []string{"theme", "add", "newPl", "import", "wave", "like", "play", "search", "settings"} {
		if width(sep) <= z.W-2 {
			break
		}
		for i, k := range keys {
			if k[0] == drop {
				keys = append(keys[:i], keys[i+1:]...)
				break
			}
		}
	}
	x := max(0, (z.W-width(sep))/2)
	for _, k := range keys {
		key := strings.ToLower(keyShort(k[0]))
		kw, lw := runewidth.StringWidth(key), runewidth.StringWidth(k[1])
		z.put(x, y, zenInk(z.cSoft, key))
		z.put(x+kw+1, y, zenInk(lerp3(z.cDeep, z.cDim, 0.8), k[1]))
		m.addZone(x, y, kw+1+lw, 1, "btn", 0, k[0])
		x += kw + 1 + lw + sep
	}
}

// ---------------- the screens ----------------

func viewZen(m *model, W, H int) string {
	z := zenNew(m, W, H)
	switch {
	case m.karaoke && !m.settings && !m.help:
		z.karaokePage()
	case m.settings:
		z.settingsPage()
	case m.help:
		z.helpPage()
	default:
		z.mainPage()
	}
	return z.render()
}

func (z *zenView) mainPage() {
	m, W, H := z.m, z.W, z.H
	y, gap, under := 0, 0, false
	switch {
	case H < 20: // small: the picture beside the title, no circle
		z.nowCompact(0)
		y = 5
	case H < 30: // the circle on top, everything close together
		eh := max(5, min(9, min((H-10)/2, (W-6)/2)))
		z.enso((W-eh*2)/2, 0, eh, true, "cover", "")
		z.nowText(z.colX, eh, z.colW, true)
		z.progress(z.colX, eh+2, z.colW)
		z.controls(z.colX, eh+3, z.colW)
		y, under = eh+5, H >= 26
	default: // room to breathe
		eh := max(8, min(22, min(int(float64(H-14)*0.42+0.5), (W-6)/2)))
		z.enso((W-eh*2)/2, 1, eh, true, "cover", "")
		if ox := (W+eh*2)/2 + 5; eqMode(m.cfg) == eqOrb && W-ox-3 >= 12 && eh >= 6 { // the Pulsar beside the circle: one quiet ring of ink
			ow, oh := min(20, W-ox-3), min(eh-2, 8)
			sk := &orbSkin{a: mustHex(th.Text), b: lerp3(mustHex(th.Text), th.A, 0.5), c: mustHex(th.Dim), bg: [3]float64{11, 14, 20}, hollow: true, noSparks: true, thin: 0.3}
			for j, ln := range m.viewOrbSkin(ow, oh, sk) {
				z.put(ox, 1+(eh-oh)/2+j, ln)
			}
		}
		z.nowText(z.colX, eh+2, z.colW, true)
		pw := min(z.colW, 84)
		z.progress((W-pw)/2, eh+5, pw)
		z.controls(z.colX, eh+6, z.colW)
		y, gap, under = eh+8, 1, true
	}
	m.addArea("vol", 0, 0, W, y)
	z.playlists(y, under)
	trY := y + 1
	if under {
		trY++
	}
	m.addArea("pl", 0, y, W, trY-y)
	rows, noteY := H-3-trY, H-3
	if under {
		rows, noteY = H-2-trY-gap, y+1 // the note sits beside the underline
	}
	m.addArea("tr", 0, trY, W, H-trY)
	z.tracks(z.colX, trY, z.colW, rows, gap, noteY)
	z.status(H-2, z.queueNote())
	z.hints(H - 1)
}

// pageTop: the small now-playing block (when there is room) and a caption;
// returns the first free row
func (z *zenView) pageTop(caption string, need int) int {
	y := 0
	if z.H-2-need >= 7 {
		z.nowCompact(1)
		z.m.addArea("vol", 0, 0, z.W, 5)
		y = 6
	}
	if z.H-2-need-y >= 2 {
		c := strings.Join(strings.Split(caption, ""), " ")
		z.center(y, zenInk(z.cFaint, "·   ")+zenInk(z.cDim, c)+zenInk(z.cFaint, "   ·"))
		y += 2
	}
	return y
}

func (z *zenView) settingsPage() {
	m, W, H := z.m, z.W, z.H
	y := z.pageTop("settings", 12) // the list scrolls: a dozen rows are enough
	iw := min(W-4, 78)
	x := (W - iw) / 2
	ph := H - 2 - y
	m.addArea("set", 0, y, W, ph)
	for i, l := range m.panelSettings(x, y, iw, ph) {
		if i < ph {
			z.put(x, y+i, trunc2(l, iw))
		}
	}
	z.clrL, z.clrR = min(z.clrL, x-3), max(z.clrR, x+iw+3)
	z.status(H-2, "")
	z.hints(H - 1)
}

func (z *zenView) helpPage() {
	m, W, H := z.m, z.W, z.H
	hw := min(W-4, 88)
	lines := m.helpLines(hw)
	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	if len(lines) > H-2 { // small window: the empty lines go first
		kept := lines[:0:0]
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				kept = append(kept, l)
			}
		}
		lines = kept
	}
	if n := len(lines); n > H-2 && H > 3 { // still too long: how to close it stays in sight
		lines = append(lines[:H-3:H-3], lines[n-1])
	}
	y := 0
	if len(lines) <= H-4 {
		y = z.pageTop("help", len(lines))
	}
	mw := 0
	for _, l := range lines {
		mw = max(mw, min(hw, lipgloss.Width(l)))
	}
	x := (W - mw) / 2
	for i, l := range lines {
		if y+i < H-2 {
			z.put(x, y+i, trunc2(l, hw))
		}
	}
	m.addArea("pl", 0, y, W, H-y)
	z.clrL, z.clrR = min(z.clrL, x-3), max(z.clrR, x+mw+3)
	z.status(H-2, "")
	z.hints(H - 1)
}

// ---------------- karaoke: a haiku page ----------------

// zenBig writes s large, w cells wide: a system font rasterized into Braille
// dots, the same stipple as the ensō (half-blocks on the classic console).
// nil: no font, or it does not fit into room rows.
func zenBig(s string, px, w, room int, a, b [3]float64) []string {
	sx, sy := 2, 4
	if legacyConsole {
		sx, sy, px = 1, 2, px*5/8
	}
	face := fitFace(s, px, w*sx, room*sy/2)
	if face == nil {
		return nil
	}
	if m := face.Metrics(); !legacyConsole && (m.Ascent+m.Descent).Ceil() < 12 { // too coarse to read: plain text is better
		return nil
	}
	var out []string
	var blank []bool
	for _, br := range bigText(face, s, w*sx) {
		h := br.alpha.Bounds().Dy()
		for r := 0; r*sy < h; r++ {
			var sb strings.Builder
			empty, plain := true, true
			for x := 0; x < w; x++ {
				col := lerp3(a, b, float64(x)/float64(max(1, w-1)))
				g := ""
				if legacyConsole {
					a1 := smooth(0.12, 0.8, float64(br.alpha.AlphaAt(x, r*2).A)/255)
					a2 := smooth(0.12, 0.8, float64(br.alpha.AlphaAt(x, r*2+1).A)/255)
					if a1 >= 0.05 || a2 >= 0.05 {
						g = "\x1b[38;2;" + rgbNums(lerp3(zenBG, col, a1)) + ";48;2;" + rgbNums(lerp3(zenBG, col, a2)) + "m▀"
					}
				} else {
					bits := rune(0)
					for j := 0; j < 4; j++ {
						if br.alpha.AlphaAt(x*2, r*4+j).A > 110 {
							bits |= []rune{0x01, 0x02, 0x04, 0x40}[j]
						}
						if br.alpha.AlphaAt(x*2+1, r*4+j).A > 110 {
							bits |= []rune{0x08, 0x10, 0x20, 0x80}[j]
						}
					}
					if bits != 0 {
						g = "\x1b[38;2;" + rgbNums(col) + "m" + string(rune(0x2800)+bits)
					}
				}
				if g == "" {
					if !plain {
						sb.WriteString("\x1b[0m")
						plain = true
					}
					sb.WriteByte(' ')
					continue
				}
				sb.WriteString(g)
				empty, plain = false, false
			}
			sb.WriteString("\x1b[0m")
			out, blank = append(out, sb.String()), append(blank, empty)
		}
	}
	for len(out) > 0 && blank[0] {
		out, blank = out[1:], blank[1:]
	}
	for len(out) > 0 && blank[len(out)-1] {
		out, blank = out[:len(out)-1], blank[:len(out)-1]
	}
	return out
}

func (z *zenView) karaokePage() {
	m, W, H := z.m, z.W, z.H
	m.addArea("vol", 0, 0, W, H)
	kW := min(W-4, max(64, min(150, W*85/100)))
	kX := (W - kW) / 2
	z.clrL, z.clrR = kX-3, kX+kW+3

	// on top: the small circle (click = pause / play)
	top := 0
	switch {
	case H < 20:
		z.enso(W/2-3, 0, 3, false, "btn", "play")
		top = 3
	default:
		eh := max(5, min(9, H/5))
		z.enso(W/2-eh, 1, eh, true, "btn", "play")
		top = eh + 2
	}

	// below: what plays, the progress line, the controls
	title, artist, _, t := z.titleArtist()
	by := H - 5
	if H >= 30 {
		by-- // a breath between the controls and the service rows
	}
	if t != nil {
		ts := trunc(title, kW/2)
		as := trunc(artist, kW-runewidth.StringWidth(ts)-5)
		tw, aw := runewidth.StringWidth(ts), runewidth.StringWidth(as)
		x := (W - tw - aw - 5) / 2
		if aw == 0 {
			x = (W - tw) / 2
		}
		z.put(x, by, zenInk(z.cSoft, ts))
		m.addNowLink(x, by, ts, "song")
		if aw > 0 {
			z.put(x+tw+2, by, zenInk(z.cFaint, "·"))
			z.put(x+tw+5, by, zenInk(z.cDim, as))
			m.addNowLink(x+tw+5, by, as, "artist")
		}
	}
	pw := min(kW, 84)
	z.progress((W-pw)/2, by+1, pw)
	z.controls(kX, by+2, kW)
	idle := Tf("karaokeHint", keyLabel(bindings["karaoke"])) + "  ·  ↑↓ " + T("lyrSizeHint")

	// the page itself
	y0, y1 := top, by-1 // rows y0 … y1-1
	if H >= 24 {
		y1--
	}
	hr := y1 - y0
	side := 9 // the margin of the ink stroke
	if W < 80 {
		side = 3
	}
	tw := kW - 2*side
	tx := (W - tw) / 2
	line := func(y int, s string, col [3]float64, bold bool) {
		if runewidth.StringWidth(s) > tw {
			s = runewidth.Truncate(s, tw, "…")
		}
		x := tx + (tw-runewidth.StringWidth(s))/2
		if bold {
			z.put(x, y, zenBold(col, s))
		} else {
			z.put(x, y, zenInk(col, s))
		}
	}
	var l *lyrics
	if t != nil {
		l = m.lyr[trackKey(*t)]
	}
	mid := y0 + hr/2
	switch {
	case t == nil:
		line(mid, sanitize(T("karaokeIdle")), z.cDim, false)
	case l == nil:
		line(mid, sanitize(T("lyricsLoading")), z.cDim, false)
	case len(l.lines) == 0:
		line(mid, sanitize(T("lyricsNone")), z.cDim, false)
	default:
		if !l.synced {
			idle += "  ·  " + T("lyricsPlain")
		}
		cur := l.current(m.pos, m.dur)
		text := func(i int) string {
			if i < 0 || i >= len(l.lines) {
				return ""
			}
			if s := sanitize(l.lines[i].text); s != "" {
				return s
			}
			return "♪"
		}
		ci := max(0, cur)
		ink, ink2 := z.cHi, lerp3(z.cHi, z.cSeal, 0.3)
		if cur < 0 { // the song has not come to its first line yet
			ink, ink2 = z.cDim, z.cDim
		}
		size := lyrSize(m.cfg)
		var block []string
		if size >= 3 {
			room, px := max(2, hr-4), 18
			if size == 4 {
				px = 28
			}
			block = zenBig(text(ci), px, tw, room, ink, ink2)
		}
		bh := max(1, len(block))
		topY := y0 + (hr-bh)/2
		if block != nil {
			for i, b := range block {
				z.put(tx, topY+i, b)
			}
		} else {
			s := text(ci)
			if size >= 2 {
				if sp := strings.Join(strings.Split(s, ""), " "); runewidth.StringWidth(sp) <= tw {
					s = sp
				}
			}
			line(topY, s, ink, true)
		}
		// one line before, one line after — nothing else
		d := 1
		if hr >= bh+6 {
			d = 2
		}
		if hr >= bh+12 && size > 1 {
			d = 3
		}
		if py := topY - d; py >= y0 {
			line(py, text(ci-1), lerp3(zenBG, z.cDim, 0.8), false)
		}
		if ny := topY + bh - 1 + d; ny < y1 {
			nx := ci + 1
			if cur < 0 {
				nx = 1
			}
			line(ny, text(nx), lerp3(zenBG, z.cText, 0.6), false)
		}
	}

	// the ink stroke: the time runs down along the page
	if hr >= 3 {
		sx := kX + side - 3
		if W < 80 {
			sx = kX
		}
		frac := 0.0
		if m.dur > 0 {
			frac = math.Max(0, math.Min(1, m.pos/m.dur))
		}
		at := int(frac*float64(hr-1) + 0.5)
		rest := "╎"
		if legacyConsole {
			rest = "│"
		}
		for i := 0; i < hr; i++ {
			switch {
			case i == at && t != nil:
				z.put(sx, y0+i, zenInk(z.cSeal, z.dot))
				if W >= 80 {
					z.put(sx-2-len(fmtDur(m.pos)), y0+i, zenInk(z.cDim, fmtDur(m.pos)))
				}
			case i < at:
				z.put(sx, y0+i, zenInk(lerp3(z.cFaint, z.cSoft, float64(i+1)/float64(at+1)), "│"))
			default:
				z.put(sx, y0+i, zenInk(lerp3(zenBG, z.cDeep, 0.9), rest))
			}
		}
	}
	z.status(H-2, idle)
	z.hints(H - 1)
}
