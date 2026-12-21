package main

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"golang.org/x/image/font"
)

// Style "cosmos" — the Observatory. The playing track is a planet in the middle
// of the screen: the cover is the texture of a sphere that turns with the music,
// its night side is dark, its atmosphere glows on the beat and the visualizer is
// a corona of flares around it. The progress is an orbit: a ring around the
// planet with a moon that makes one revolution per track (and a straight seek bar
// below). The playlists and the tracks are two instrument panels on the sides,
// drawn with thin rounded frames broken by gaps and star markers. Everything
// floats on a twinkling parallax starfield that shows through every empty cell.
//
// The screen is composed on a cell canvas: ready-made ANSI lines (lists, footer)
// are parsed into cells, so the stars shine through their blanks too.

var (
	cosmosBG = [3]float64{11, 14, 20}
	cosmosT0 = time.Now()
)

// cosmosClock: seconds for the style's own motion; frozen in the low-performance mode
func cosmosClock() float64 {
	if lowPerfOn {
		return 4.2
	}
	return time.Since(cosmosT0).Seconds()
}

type cosmosGlyphs struct {
	tl, tr, bl, br, h, v, thumb string
	stars                       [4]string
	fill, rest                  string
	volOn, volOff               string
}

func cosmosGl() cosmosGlyphs {
	if legacyConsole {
		return cosmosGlyphs{tl: "┌", tr: "┐", bl: "└", br: "┘", h: "─", v: "│", thumb: "║",
			stars: [4]string{"·", "*", "+", "•"}, fill: "═", rest: "─", volOn: "■", volOff: "·"}
	}
	return cosmosGlyphs{tl: "╭", tr: "╮", bl: "╰", br: "╯", h: "─", v: "│", thumb: "┃",
		stars: [4]string{"·", "✦", "⋆", "✧"}, fill: "━", rest: "┄", volOn: "■", volOff: "·"}
}

func cosmosFg(c [3]float64) string   { return "\x1b[38;2;" + rgbNums(c) + "m" }
func cosmosBold(c [3]float64) string { return "\x1b[1m\x1b[38;2;" + rgbNums(c) + "m" }
func cosmosMix(c [3]float64, k float64) [3]float64 {
	return lerp3(cosmosBG, c, k)
}
func cosmosClamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// ---------------- the canvas ----------------

type cosmosCell struct {
	s     string // glyph; "" = the right half of a wide rune
	sgr   string // colors of the glyph (no reset inside)
	set   bool   // something is drawn here
	quiet bool   // inside a panel: only faint stars
}

type cosmosCanvas struct {
	w, h  int
	cells []cosmosCell
	dust  []string // thin marks (orbit, rails, meteors) waiting for a free cell
	dcol  [][3]float64
}

func newCosmosCanvas(w, h int) *cosmosCanvas {
	return &cosmosCanvas{w: w, h: h, cells: make([]cosmosCell, w*h), dust: make([]string, w*h), dcol: make([][3]float64, w*h)}
}

func (c *cosmosCanvas) at(x, y int) *cosmosCell {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return nil
	}
	return &c.cells[y*c.w+x]
}

// put writes plain text (runewidth aware), returns the cells used
func (c *cosmosCanvas) put(x, y int, s, sgr string) int {
	x0 := x
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x+rw > c.w {
			break
		}
		if cl := c.at(x, y); cl != nil {
			if r == ' ' {
				*cl = cosmosCell{quiet: true}
			} else {
				*cl = cosmosCell{s: string(r), sgr: sgr, set: true}
				if rw == 2 {
					if n := c.at(x+1, y); n != nil {
						*n = cosmosCell{set: true}
					}
				}
			}
		}
		x += rw
	}
	return x - x0
}

// putC: plain text centered in [x, x+w)
func (c *cosmosCanvas) putC(x, y, w int, s, sgr string) {
	c.put(x+max(0, (w-runewidth.StringWidth(s))/2), y, s, sgr)
}

// ansi draws a ready ANSI string, at most maxW cells; blanks without a
// background stay transparent (the stars show through). Returns the cells used.
func (c *cosmosCanvas) ansi(x, y int, s string, maxW int) int {
	x0 := x
	var fg, bg, attr, cur string
	solid := false // reverse video / underline: blanks are visible
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := i + 1
			if j < len(s) && s[j] == '[' {
				k := j + 1
				for k < len(s) && (s[k] < 0x40 || s[k] > 0x7e) {
					k++
				}
				if k < len(s) && s[k] == 'm' {
					ps := strings.Split(s[j+1:k], ";")
					for n := 0; n < len(ps); n++ {
						switch p := ps[n]; p {
						case "", "0":
							fg, bg, attr, solid = "", "", "", false
						case "38", "48":
							seq := ""
							if n+4 < len(ps) && ps[n+1] == "2" {
								seq = "\x1b[" + p + ";2;" + ps[n+2] + ";" + ps[n+3] + ";" + ps[n+4] + "m"
								n += 4
							} else if n+2 < len(ps) && ps[n+1] == "5" {
								seq = "\x1b[" + p + ";5;" + ps[n+2] + "m"
								n += 2
							}
							if p == "38" {
								fg = seq
							} else {
								bg = seq
							}
						case "39":
							fg = ""
						case "49":
							bg = ""
						case "1", "2", "3", "4", "7", "9":
							if p == "7" || p == "4" {
								solid = true
							}
							if code := "\x1b[" + p + "m"; !strings.Contains(attr, code) {
								attr += code
							}
						}
					}
					cur = attr + fg + bg
				}
				i = min(len(s), k+1)
				continue
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x+rw > x0+maxW || x+rw > c.w {
			break
		}
		if cl := c.at(x, y); cl != nil {
			if r == ' ' && bg == "" && !solid {
				cl.quiet = true
			} else {
				*cl = cosmosCell{s: string(r), sgr: cur, set: true}
				if rw == 2 {
					if n := c.at(x+1, y); n != nil {
						*n = cosmosCell{set: true}
					}
				}
			}
		}
		x += rw
	}
	return x - x0
}

// half: one cell of two half-block sub-pixels (a < 0.05 = empty)
func (c *cosmosCanvas) half(x, y int, top, bot [3]float64, hasTop, hasBot bool) {
	cl := c.at(x, y)
	if cl == nil || (!hasTop && !hasBot) {
		return
	}
	switch {
	case hasTop && hasBot:
		*cl = cosmosCell{s: "▀", sgr: cosmosFg(top) + "\x1b[48;2;" + rgbNums(bot) + "m", set: true}
	case hasTop:
		*cl = cosmosCell{s: "▀", sgr: cosmosFg(top), set: true}
	default:
		*cl = cosmosCell{s: "▄", sgr: cosmosFg(bot), set: true}
	}
}

// plot leaves a thin mark in a cell; it shows only if nothing else is drawn there
func (c *cosmosCanvas) plot(x, y int, g string, col [3]float64) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	c.dust[y*c.w+x], c.dcol[y*c.w+x] = g, col
}

// flushDust turns the marks into glyphs in the cells that are still free
func (c *cosmosCanvas) flushDust() {
	for i := range c.cells {
		if c.dust[i] == "" || c.cells[i].set {
			continue
		}
		c.cells[i] = cosmosCell{s: c.dust[i], sgr: cosmosFg(c.dcol[i]), set: true, quiet: c.cells[i].quiet}
	}
}

func (c *cosmosCanvas) lines() []string {
	out := make([]string, c.h)
	var sb strings.Builder
	for y := 0; y < c.h; y++ {
		sb.Reset()
		last := ""
		plain := true
		for x := 0; x < c.w; x++ {
			cl := &c.cells[y*c.w+x]
			if !cl.set {
				if !plain {
					sb.WriteString("\x1b[0m")
					plain, last = true, ""
				}
				sb.WriteByte(' ')
				continue
			}
			if cl.s == "" {
				continue
			}
			if plain || cl.sgr != last {
				if !plain {
					sb.WriteString("\x1b[0m")
				}
				sb.WriteString(cl.sgr)
				last, plain = cl.sgr, false
			}
			sb.WriteString(cl.s)
		}
		if !plain {
			sb.WriteString("\x1b[0m")
		}
		out[y] = sb.String()
	}
	return out
}

// ---------------- the sky ----------------

type cosmosStar struct {
	x, y         float64
	phase, speed float64
	layer, tint  int
}

var cosmosSky struct {
	w, h  int
	stars []cosmosStar
}

func cosmosStars(w, h int) []cosmosStar {
	if cosmosSky.w == w && cosmosSky.h == h {
		return cosmosSky.stars
	}
	rng := rand.New(rand.NewSource(int64(w*977 + h*31 + 5)))
	n := w * h / 17
	st := make([]cosmosStar, 0, n)
	for i := 0; i < n; i++ {
		layer := 0 // far: many, faint, slow
		if k := rng.Float64(); k > 0.9 {
			layer = 2
		} else if k > 0.58 {
			layer = 1
		}
		st = append(st, cosmosStar{rng.Float64() * float64(w), float64(rng.Intn(h)), rng.Float64() * 2 * math.Pi,
			0.5 + rng.Float64()*1.9, layer, rng.Intn(4)})
	}
	cosmosSky.w, cosmosSky.h, cosmosSky.stars = w, h, st
	return st
}

// sky fills the free cells with the starfield: three layers drifting at
// different speeds (parallax), every star twinkling at its own pace
func (c *cosmosCanvas) sky(t float64) {
	gl := cosmosGl()
	text := mustHex(th.Text)
	drift := [3]float64{0.1, 0.27, 0.6}
	for _, s := range cosmosStars(c.w, c.h) {
		x := int(math.Mod(s.x+t*drift[s.layer], float64(c.w)))
		cl := c.at(x, int(s.y))
		if cl == nil || cl.set {
			continue
		}
		// never squeezed between two glyphs: it would read as punctuation
		if l, r := c.at(x-1, int(s.y)), c.at(x+1, int(s.y)); (l != nil && l.set) || (r != nil && r.set) {
			continue
		}
		b := 0.5 + 0.5*math.Sin(t*s.speed+s.phase)
		b *= b
		var k float64
		g := gl.stars[0]
		switch s.layer {
		case 0:
			k = 0.16 + 0.26*b
		case 1:
			k = 0.22 + 0.45*b
			if b > 0.8 {
				g = gl.stars[2]
			}
		default:
			k = 0.3 + 0.7*b
			g = gl.stars[2]
			if b > 0.55 {
				g = gl.stars[1+s.tint%3]
			}
		}
		if cl.quiet { // behind a panel: a faint dot, never a big glyph
			k *= 0.42
			g = gl.stars[0]
		}
		if k < 0.07 {
			continue
		}
		tint := [][3]float64{text, th.A, th.B, th.C}[s.tint]
		col := cosmosMix(lerp3(tint, text, 0.35), k)
		cl.s, cl.sgr, cl.set = g, cosmosFg(col), true
	}
}

// meteor: now and then a shooting star crosses a part of the sky
func (c *cosmosCanvas) meteor(t float64) {
	const period, life = 12.0, 1.1
	n := math.Floor(t / period)
	u := (t - n*period) / life
	if lowPerfOn || u >= 1 {
		return
	}
	gl := cosmosGl()
	rng := rand.New(rand.NewSource(int64(n)*7919 + 17))
	W, H := float64(c.w), float64(c.h)
	sx, sy := (0.15+0.7*rng.Float64())*W, rng.Float64()*0.35*H
	dx, dy := 1.0, 0.16+0.16*rng.Float64() // in cells: a shallow diagonal
	if rng.Intn(2) == 0 {
		dx = -1
	}
	length := (0.25 + 0.2*rng.Float64()) * math.Min(W, H*3)
	head := length * (1 - (1-u)*(1-u))
	tail := math.Max(5, length*0.4)
	hot := lerp3(th.A, [3]float64{255, 255, 255}, 0.7)
	fade := math.Min(1, (1-u)*4)
	for d := math.Max(0, head-tail); d <= head; d++ {
		k := (d - (head - tail)) / tail
		g := gl.stars[0]
		switch {
		case d+1 > head:
			g = gl.stars[1]
		case k > 0.6:
			g = "•"
		}
		c.plot(int(sx+dx*d), int(sy+dy*d), g, cosmosMix(lerp3(th.C, hot, k), (0.15+0.85*k*k)*fade))
	}
}

// ---------------- frames ----------------

type cosmosFrame struct {
	title          string
	focus          bool
	info           string // readout in the bottom border
	thumbY, thumbH int    // scroll mark on the right side (rows inside; thumbH 0 = none)
}

// frame draws a thin rounded frame broken by gaps and star markers; the focused
// one is bright and a glint of light runs around it
func (c *cosmosCanvas) frame(x, y, w, h int, f cosmosFrame, t float64) {
	if w < 4 || h < 2 {
		return
	}
	gl := cosmosGl()
	per := float64(2 * (w + h))
	glint := math.Mod(t*0.07, 1) * per
	col := func(dx, dy int) [3]float64 {
		if !f.focus {
			return cosmosMix(th.C, 0.74)
		}
		base := lerp3(lerp3(th.A, th.B, float64(dx+dy)/float64(w+h)), cosmosBG, 0.22)
		var s float64 // position along the perimeter, clockwise from the top left corner
		switch {
		case dy == 0:
			s = float64(dx)
		case dx == w-1:
			s = float64(w + dy)
		case dy == h-1:
			s = float64(w + h + (w - 1 - dx))
		default:
			s = float64(2*w + h + (h - 1 - dy))
		}
		d := math.Abs(s - glint)
		d = math.Min(d, per-d)
		if d < 9 && !lowPerfOn {
			k := 1 - d/9
			base = lerp3(base, lerp3(th.A, [3]float64{255, 255, 255}, 0.75), k*k)
		}
		return base
	}
	set := func(dx, dy int, g string) {
		if cl := c.at(x+dx, y+dy); cl != nil {
			if g == " " {
				*cl = cosmosCell{}
				return
			}
			*cl = cosmosCell{s: g, sgr: cosmosFg(col(dx, dy)), set: true}
		}
	}
	mark := func(dx, dy, i int) {
		if cl := c.at(x+dx, y+dy); cl != nil {
			k := 0.55
			if f.focus {
				k = 1
			}
			*cl = cosmosCell{s: gl.stars[i], sgr: cosmosFg(cosmosMix(lerp3(th.B, mustHex(th.Text), 0.4), k)), set: true}
		}
	}
	for dy := 1; dy < h-1; dy++ {
		for dx := 1; dx < w-1; dx++ {
			if cl := c.at(x+dx, y+dy); cl != nil {
				cl.quiet = true
			}
		}
	}
	for dx := 1; dx < w-1; dx++ {
		set(dx, 0, gl.h)
		set(dx, h-1, gl.h)
	}
	for dy := 1; dy < h-1; dy++ {
		set(0, dy, gl.v)
		set(w-1, dy, gl.v)
	}
	set(0, 0, gl.tl)
	set(w-1, 0, gl.tr)
	set(0, h-1, gl.bl)
	set(w-1, h-1, gl.br)

	// the caption: ╭─ ✦ TITLE ──
	title := trunc(f.title, w-12)
	tw := runewidth.StringWidth(title)
	tEnd := 2
	if tw > 0 && w >= 14 {
		set(2, 0, " ")
		mark(3, 0, 1)
		set(4, 0, " ")
		sgr := cosmosFg(mustHex(th.Dim))
		if f.focus {
			sgr = cosmosBold(th.A)
		}
		c.put(x+5, y, title, sgr)
		set(5+tw, 0, " ")
		tEnd = 6 + tw
	}
	// gaps with a small star: top right, bottom left, one on each side
	if g := w * 3 / 4; g-1 > tEnd+1 && g+2 < w-2 {
		set(g-1, 0, " ")
		mark(g, 0, 0)
		set(g+1, 0, " ")
		set(g+2, 0, " ")
	}
	infoX := w
	if f.info != "" && runewidth.StringWidth(f.info)+8 < w {
		iw := runewidth.StringWidth(f.info)
		infoX = w - 3 - iw - 1
		set(infoX, h-1, " ")
		c.put(x+infoX+1, y+h-1, f.info, cosmosFg(mustHex(th.Dim)))
		set(infoX+1+iw, h-1, " ")
	}
	if g := w / 4; g > 2 && g+3 < infoX {
		set(g-1, h-1, " ")
		set(g, h-1, " ")
		mark(g+1, h-1, 3)
		set(g+2, h-1, " ")
	}
	if h >= 7 {
		gy := 1 + (h-2)*5/8
		mark(0, gy, 0)
		if h >= 12 {
			set(0, gy+1, " ")
		}
		if f.thumbH == 0 {
			gy = 1 + (h-2)/3
			mark(w-1, gy, 0)
			if h >= 12 {
				set(w-1, gy-1, " ")
			}
		}
	}
	// the scroll mark: a heavier, brighter piece of the right side
	for i := 0; i < f.thumbH; i++ {
		if dy := 1 + f.thumbY + i; dy < h-1 {
			if cl := c.at(x+w-1, y+dy); cl != nil {
				*cl = cosmosCell{s: gl.thumb, sgr: cosmosFg(lerp3(th.A, th.B, 0.3)), set: true}
			}
		}
	}
}

// panel puts ready lines inside a frame (clipped to its inner size)
func (c *cosmosCanvas) panel(x, y, w, h int, lines []string) {
	for i := 0; i < len(lines) && i < h; i++ {
		c.ansi(x, y+i, lines[i], w)
	}
}

// cosmosThumb: where the scroll mark sits for a list of total rows, rows visible, off scrolled
func cosmosThumb(off, total, rows int) (ty, tn int) {
	if total <= rows || rows < 3 {
		return 0, 0
	}
	tn = max(1, rows*rows/total)
	ty = int(float64(off)/float64(total-rows)*float64(rows-tn) + 0.5)
	return max(0, min(rows-tn, ty)), tn
}

// ---------------- the planet ----------------

type cosmosPx struct {
	c [3]float64
	a float64
}

var cosmosBuf []cosmosPx

func cosmosBeat(m *model) float64 {
	if m.nowPlaying() == nil {
		return 0
	}
	if m.liveEQ() {
		return cosmosClamp01(m.bt.kick * 1.3)
	}
	s := 0.0
	for _, v := range m.eq {
		s += v
	}
	return cosmosClamp01(s / float64(len(m.eq)))
}

// cosmosBand: the visualizer level at f = 0…1 along the bands, smoothly interpolated
func cosmosBand(m *model, f float64) float64 {
	p := cosmosClamp01(f) * float64(len(m.eq)-1)
	i := int(p)
	if i >= len(m.eq)-1 {
		return m.eq[len(m.eq)-1]
	}
	k := p - float64(i)
	k = k * k * (3 - 2*k)
	return m.eq[i] + (m.eq[i+1]-m.eq[i])*k
}

// cosmosScene draws the planet with its corona, orbit ring and moon into the
// area x, y, w × h cells; returns the rectangle of the planet's disc
func cosmosScene(c *cosmosCanvas, m *model, x, y, w, h int) (px, py, pw, ph int) {
	if w < 4 || h < 2 {
		return x, y, max(1, w), max(1, h)
	}
	sw, sh := w, h*2 // sub-pixels: one cell wide, half a cell high (square)
	cx, cy := float64(sw)/2, float64(sh)/2
	R := math.Min(float64(sw-2)/3.0, float64(sh-1)/2.75)
	R = math.Max(1.8, R)
	ra := math.Max(R+1.5, math.Min(R*1.7, float64(sw)/2-1.2)) // orbit: half axes
	rb := math.Max(R+1, math.Min(R*1.33, float64(sh)/2-0.6))
	live := m.nowPlaying() != nil
	beat := cosmosBeat(m)
	rot := m.angle
	const tilt = -0.36
	ct, st := math.Cos(tilt), math.Sin(tilt)
	lx, ly, lz := -0.56, -0.42, 0.71 // where the sun is
	l2 := math.Hypot(lx, ly)
	n := m.cover.n
	tex := func(u, v float64) (r, g, b float64) { // bilinear, wraps around in u
		fx := u * float64(n)
		fy := cosmosClamp01(v) * float64(n-1)
		x0, y0 := int(math.Floor(fx)), int(fy)
		kx, ky := fx-float64(x0), fy-float64(y0)
		x0 = ((x0 % n) + n) % n
		x1, y1 := (x0+1)%n, min(n-1, y0+1)
		p00, p10, p01, p11 := m.cover.px[y0*n+x0], m.cover.px[y0*n+x1], m.cover.px[y1*n+x0], m.cover.px[y1*n+x1]
		mix := func(i int) float64 {
			a := float64(p00[i]) + (float64(p10[i])-float64(p00[i]))*kx
			b := float64(p01[i]) + (float64(p11[i])-float64(p01[i]))*kx
			return a + (b-a)*ky
		}
		return mix(0), mix(1), mix(2)
	}
	atm := lerp3(th.A, th.B, 0.3)
	hot := lerp3(th.A, [3]float64{255, 255, 255}, 0.55)
	glowW := math.Max(1.6, R*0.2)
	// color and coverage of the scene at a sub-pixel position
	sample := func(fx, fy float64) (col [3]float64, a float64) {
		dx, dy := fx-cx, fy-cy
		r := math.Hypot(dx, dy)
		if r <= R { // the sphere
			nx, ny := dx/R, dy/R
			nz := math.Sqrt(math.Max(0, 1-nx*nx-ny*ny))
			tx, ty := nx*ct-ny*st, nx*st+ny*ct
			lon := math.Atan2(tx, nz) + rot
			u := lon / math.Pi
			u -= math.Floor(u)
			cr, cg, cb := tex(u, (ty+1)/2)
			if !live { // nothing plays: a cold, grey world
				lum := 0.3*cr + 0.59*cg + 0.11*cb
				cr, cg, cb = (cr+lum)/2*0.6, (cg+lum)/2*0.6, (cb+lum)/2*0.6
			}
			d := cosmosClamp01(nx*lx + ny*ly + nz*lz + 0.1)
			day := math.Pow(d, 0.8)
			k := 0.07 + 1.05*day
			cr, cg, cb = cr*k+th.C[0]*0.05, cg*k+th.C[1]*0.05, cb*k+th.C[2]*0.05
			rim := math.Pow(1-nz, 2.6) * (0.2 + 0.8*day) * (0.5 + 0.7*beat) // the atmosphere on the limb
			cr, cg, cb = cr+atm[0]*rim, cg+atm[1]*rim, cb+atm[2]*rim
			hx, hy, hz := lx, ly, lz+1
			hn := math.Sqrt(hx*hx + hy*hy + hz*hz)
			if sp := (nx*hx + ny*hy + nz*hz) / hn; sp > 0.93 {
				g := math.Pow((sp-0.93)/0.07, 2) * 70
				cr, cg, cb = cr+g, cg+g, cb+g
			}
			edge := cosmosClamp01((R - r) + 0.5) // soften the outline
			return [3]float64{clamp(cr), clamp(cg), clamp(cb)}, 0.35 + 0.65*edge
		}
		d := r - R
		ux, uy := dx/r, dy/r
		// the atmosphere: a halo, brighter on the sunny side and on the beat
		sun := 0.4 + 0.6*cosmosClamp01(0.5+0.5*(ux*lx+uy*ly)/l2)
		g := cosmosClamp01(1 - d/glowW)
		ig := g * g * (0.3 + 0.6*beat) * sun
		col = atm
		a = ig
		if live { // the corona: flares as long as the visualizer bands, bass on top
			psi := math.Atan2(dx, -dy)
			e := cosmosBand(m, math.Abs(psi)/math.Pi)
			strand := 0.5 + 0.5*math.Sin(psi*17+rot+2.2*math.Sin(psi*3))
			strand *= 0.55 + 0.45*math.Sin(psi*7-rot+1)
			ring := 1 / math.Sqrt(ux*ux/(ra*ra)+uy*uy/(rb*rb))
			length := e * (0.3 + 0.7*strand) * math.Max(R*0.2, math.Min(R*0.6, (ring-R)*1.25))
			if length > 0.4 && d < length {
				k := d / length
				if fl := math.Pow(1-k, 1.3) * (0.6 + 0.4*e); fl > a {
					a = fl
					col = lerp3(hot, lerp3(th.A, th.B, k), math.Min(1, k*1.8))
				}
			}
		}
		return col, cosmosClamp01(a)
	}

	gl := cosmosGl()
	if m.artMode == 0 { // ASCII: one sample per cell, drawn with characters
		for row := 0; row < h; row++ {
			for col := 0; col < w; col++ {
				fx, fy := float64(col)+0.5, float64(row)*2+1
				cc, a := sample(fx, fy)
				inside := math.Hypot(fx-cx, fy-cy) <= R
				if a < 0.08 && !inside {
					continue
				}
				cl := c.at(x+col, y+row)
				if cl == nil {
					continue
				}
				if inside {
					lum := (0.3*cc[0] + 0.59*cc[1] + 0.11*cc[2]) / 255
					ch := ramp[min(len(ramp)-1, 1+int(lum*float64(len(ramp)-1)))]
					if mx := math.Max(cc[0], math.Max(cc[1], cc[2])); mx > 0 { // colorful glyphs, the night side still darker
						k := math.Min(255/mx, 2.4) * (0.42 + 0.58*math.Sqrt(math.Min(1, lum*1.5)))
						cc = [3]float64{clamp(cc[0] * k), clamp(cc[1] * k), clamp(cc[2] * k)}
					}
					*cl = cosmosCell{s: string(ch), sgr: cosmosFg(cc), set: true}
				} else { // the corona: rays pointing away from the planet
					dx, dy := fx-cx, fy-cy
					ch := "·"
					if a > 0.3 {
						switch ang := math.Abs(math.Atan2(dy, dx)); {
						case ang < 0.42 || ang > math.Pi-0.42:
							ch = "-"
						case math.Abs(ang-math.Pi/2) < 0.42:
							ch = "|"
						case (dx > 0) == (dy > 0):
							ch = "\\"
						default:
							ch = "/"
						}
					}
					*cl = cosmosCell{s: ch, sgr: cosmosFg(cosmosMix(cc, 0.3+0.7*a)), set: true}
				}
			}
		}
	} else {
		if len(cosmosBuf) < sw*sh {
			cosmosBuf = make([]cosmosPx, sw*sh)
		}
		buf := cosmosBuf[:sw*sh]
		for sy := 0; sy < sh; sy++ {
			for sx := 0; sx < sw; sx++ {
				cc, a := sample(float64(sx)+0.5, float64(sy)+0.5)
				buf[sy*sw+sx] = cosmosPx{cosmosMix(cc, a), a}
			}
		}
		for row := 0; row < h; row++ {
			for col := 0; col < w; col++ {
				t, b := buf[row*2*sw+col], buf[(row*2+1)*sw+col]
				c.half(x+col, y+row, t.c, b.c, t.a >= 0.06, b.a >= 0.06)
			}
		}
	}

	// the orbit: one revolution = the whole track, starting on top, clockwise
	frac := 0.0
	if m.dur > 0 && live {
		frac = cosmosClamp01(m.pos / m.dur)
	}
	steps := int(2*math.Pi*math.Max(ra, rb)*1.5) + 8
	for i := 0; i < steps; i++ {
		f := float64(i) / float64(steps)
		a := 2 * math.Pi * f
		ox, oy := x+int(cx+ra*math.Sin(a)), y+int((cy-rb*math.Cos(a))/2)
		flat := math.Abs(ra*math.Cos(a)) > math.Abs(rb*math.Sin(a))*0.9 // runs along a row: every other cell
		if f <= frac {
			k := f / math.Max(0.001, frac)
			c.plot(ox, oy, "•", cosmosMix(lerp3(th.C, th.A, k), 0.5+0.5*k))
		} else if !flat || ox%2 == 0 {
			c.plot(ox, oy, gl.stars[0], cosmosMix(th.C, 0.62))
		}
	}
	// the moon
	ma := 2 * math.Pi * frac
	mx, my := cx+ra*math.Sin(ma), cy-rb*math.Cos(ma)
	moon := lerp3(mustHex(th.Text), mustHex(th.Play), 0.55)
	if !live {
		moon = mustHex(th.Dim)
	}
	if rm := R / 8; rm >= 1.5 && m.artMode != 0 {
		rm = math.Min(rm, 3.2)
		for sy := int(my - rm - 1); sy <= int(my+rm+1); sy++ {
			for sx := int(mx - rm - 1); sx <= int(mx+rm+1); sx++ {
				dx, dy := float64(sx)+0.5-mx, float64(sy)+0.5-my
				if math.Hypot(dx, dy) > rm || sx < 0 || sy < 0 || sx >= sw || sy >= sh {
					continue
				}
				nz := math.Sqrt(math.Max(0, 1-(dx*dx+dy*dy)/(rm*rm)))
				k := 0.3 + 0.75*cosmosClamp01(dx/rm*lx+dy/rm*ly+nz*lz+0.15)
				cl := c.at(x+sx, y+sy/2)
				if cl == nil {
					continue
				}
				// merge the sub-pixel into whatever half-block is already there
				col := [3]float64{clamp(moon[0] * k), clamp(moon[1] * k), clamp(moon[2] * k)}
				cosmosMoonPx(cl, sy%2 == 0, col)
			}
		}
	} else if cl := c.at(x+int(mx), y+int(my/2)); cl != nil {
		*cl = cosmosCell{s: G.Dot, sgr: cosmosBold(moon), set: true}
	}
	px, py = x+int(cx-R+0.5), y+int((cy-R)/2+0.5)
	pw, ph = max(1, int(2*R)), max(1, int(R+0.5))
	return px, py, pw, ph
}

// cosmosMoonPx paints one half of a cell without losing the other half
func cosmosMoonPx(cl *cosmosCell, top bool, col [3]float64) {
	fg := cosmosFg(col)
	bgOf := func(c [3]float64) string { return "\x1b[48;2;" + rgbNums(c) + "m" }
	if !cl.set || (cl.s != "▀" && cl.s != "▄" && cl.s != "█") {
		if top {
			*cl = cosmosCell{s: "▀", sgr: fg, set: true}
		} else {
			*cl = cosmosCell{s: "▄", sgr: fg, set: true}
		}
		return
	}
	// a moon half-block is already here (the only thing drawn after the buffer): make it full
	if (cl.s == "▀" && !top) || (cl.s == "▄" && top) {
		if !strings.Contains(cl.sgr, "\x1b[48") {
			if top {
				*cl = cosmosCell{s: "▄", sgr: cl.sgr + bgOf(col), set: true}
			} else {
				*cl = cosmosCell{s: "▀", sgr: cl.sgr + bgOf(col), set: true}
			}
			return
		}
	}
	if top {
		*cl = cosmosCell{s: "▀", sgr: fg, set: true}
	} else {
		*cl = cosmosCell{s: "▄", sgr: fg, set: true}
	}
}

// ---------------- now playing ----------------

func cosmosLiked(m *model) bool {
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

type cosmosBtn struct {
	label, act string
	on         bool
}

func (b cosmosBtn) width() int { return runewidth.StringWidth(b.label) + 2 }

// cosmosButtons draws a row of buttons "(label)" centered in [x, x+w) and registers their zones
func cosmosButtons(c *cosmosCanvas, m *model, x, y, w int, btns []cosmosBtn) {
	total := 0
	for _, b := range btns {
		total += b.width()
	}
	gap := 1
	if total+2*(len(btns)-1) <= w-2 {
		gap = 2
	}
	total += gap * (len(btns) - 1)
	bx := x + max(0, (w-total)/2)
	for _, b := range btns {
		bw := b.width()
		if bx+bw > x+w {
			break
		}
		edge, lab := cosmosFg(cosmosMix(th.C, 0.75)), cosmosFg(mustHex(th.Text))
		if b.on {
			edge, lab = cosmosFg(th.A), cosmosBold(mustHex(th.Play))
		}
		c.put(bx, y, "(", edge)
		c.put(bx+1, y, b.label, lab)
		c.put(bx+bw-1, y, ")", edge)
		m.addZone(bx, y, bw, 1, "btn", 0, b.act)
		bx += bw + gap
	}
}

func cosmosPlayBtn(m *model) cosmosBtn {
	pp := G.Play
	switch {
	case m.playing && m.buffering:
		pp = spinner()
	case m.playing && !m.paused:
		pp = G.Pause
	}
	return cosmosBtn{pp, "play", m.playing && !m.paused}
}

func cosmosRepBtn(m *model) cosmosBtn {
	return cosmosBtn{[]string{G.Rep + " off", G.Rep + " all", G.Rep + " one", G.Wave + " sim"}[m.repeat%4], "repeat", m.repeat > 0}
}

// cosmosSeek draws "00:00 ━━━━●┄┄┄ 00:00" in [x, x+w) and registers the seek zone
func cosmosSeek(c *cosmosCanvas, m *model, x, y, w int) {
	gl := cosmosGl()
	tpos, tdur := fmtDur(m.pos), fmtDur(m.dur)
	lp, ld := runewidth.StringWidth(tpos), runewidth.StringWidth(tdur)
	pw := max(5, w-lp-ld-5)
	frac := 0.0
	if m.dur > 0 {
		frac = cosmosClamp01(m.pos / m.dur)
	}
	fill := min(pw, int(frac*float64(pw)))
	c.put(x+1, y, tpos, cosmosFg(mustHex(th.Text)))
	bx := x + 2 + lp
	for i := 0; i <= pw; i++ {
		k := float64(i) / float64(pw)
		switch {
		case i < fill:
			c.put(bx+i, y, gl.fill, cosmosFg(lerp3(cosmosMix(th.C, 0.8), th.A, float64(i)/float64(max(1, fill)))))
		case i == fill:
			c.put(bx+i, y, G.Dot, cosmosBold(lerp3(mustHex(th.Text), mustHex(th.Play), 0.55)))
		default:
			c.put(bx+i, y, gl.rest, cosmosFg(cosmosMix(th.C, 0.6-0.25*k)))
		}
	}
	c.put(bx+pw+2, y, tdur, cosmosFg(mustHex(th.Dim)))
	m.addZone(bx, y, pw+1, 1, "seek", 0, "")
}

func cosmosState(m *model) (string, [3]float64) {
	switch {
	case !m.playing:
		return G.Stop + " VOID", mustHex(th.Dim)
	case m.buffering:
		return spinner() + " WARP", th.A
	case m.paused:
		return G.Pause + " HOLD", th.B
	}
	return G.Play + " ORBIT", mustHex(th.Play)
}

// cosmosNow: the planet scene with the track console under it, in x, y, w × h
func cosmosNow(c *cosmosCanvas, m *model, x, y, w, h int) {
	gl := cosmosGl()
	row1 := []cosmosBtn{{G.Prev, "prev", false}, cosmosPlayBtn(m), {G.Next, "next", false}, {"♥", "like", cosmosLiked(m)}}
	row2 := []cosmosBtn{{G.Wave + " wave", "wave", m.wv.on}, {G.Shuf + " shuf", "shuffle", m.shuffle}, cosmosRepBtn(m)}
	bw := 0
	for _, b := range append(append([]cosmosBtn{}, row1...), row2...) {
		bw += b.width() + 1
	}
	oneRow := bw+2 <= w-2
	console := 6
	if oneRow {
		console = 5
	}
	queue := ""
	switch {
	case m.wv.on:
		queue = fmt.Sprintf("%s WAVE · +%d", G.Wave, len(m.queue)-m.qIdx-1)
		if m.wv.loading {
			queue += " " + spinner()
		}
	case m.qName != "" && m.nowPlaying() != nil:
		queue = fmt.Sprintf("%s %s  %d/%d", G.Note, sanitize(m.qName), m.qIdx+1, len(m.queue))
	}
	if queue != "" && h-console-1 >= 9 {
		console++
	} else {
		queue = ""
	}
	sceneH := max(2, h-console)
	if sceneH >= 14 { // a little air between the sky and the console
		sceneH--
	}
	px, py, pw, ph := cosmosScene(c, m, x, y, w, sceneH)
	m.addZone(px, py, pw, ph, "cover", 0, "")

	cy := y + h - console
	t := m.nowPlaying()
	title, artist, src := T("silence"), T("hintSearch"), ""
	if t != nil {
		title, artist, src = t.Title, t.Artist, srcTag(t.Source)
	}
	ts := trunc(title, w-4)
	tw := runewidth.StringWidth(ts)
	if t != nil {
		tx := x + max(0, (w-tw)/2)
		c.ansi(tx, cy, grad(ts, th.A, th.B), w)
		m.addNowLink(tx, cy, ts, "song")
	} else {
		c.putC(x, cy, w, ts, cosmosBold(cosmosMix(th.A, 0.8)))
	}
	as := trunc(artist, w-8)
	aw := runewidth.StringWidth(as)
	sw := lipgloss.Width(src)
	if strings.TrimSpace(src) == "" {
		sw = 0
	}
	ax := x + max(0, (w-aw-sw-min(sw, 1)*2)/2)
	if t != nil {
		c.put(ax, cy+1, as, cosmosFg(th.B))
		m.addNowLink(ax, cy+1, as, "artist")
		if sw > 0 {
			c.ansi(ax+aw+2, cy+1, src, sw)
			m.addNowLink(ax+aw+2, cy+1, src, "song")
		}
	} else {
		c.put(ax, cy+1, as, cosmosFg(mustHex(th.Dim)))
	}
	cosmosSeek(c, m, x, cy+2, w)
	r := cy + 3
	if oneRow {
		cosmosButtons(c, m, x, r, w, append(append([]cosmosBtn{}, row1...), row2...))
		r++
	} else {
		cosmosButtons(c, m, x, r, w, row1)
		cosmosButtons(c, m, x, r+1, w, row2)
		r += 2
	}
	// volume + state
	state, scol := cosmosState(m)
	vw := 4 + 10 + 4
	full := vw+3+runewidth.StringWidth(state) <= w-2
	total := vw
	if full {
		total += 3 + runewidth.StringWidth(state)
	}
	vx := x + max(0, (w-total)/2)
	c.put(vx, r, "vol", cosmosFg(mustHex(th.Dim)))
	vb := (m.vol*10 + 100) / 200
	for i := 0; i < 10; i++ {
		if i < vb {
			c.put(vx+4+i, r, gl.volOn, cosmosFg(lerp3(cosmosMix(th.C, 0.85), th.A, float64(i)/9)))
		} else {
			c.put(vx+4+i, r, gl.volOff, cosmosFg(mustHex(th.Dim)))
		}
	}
	c.put(vx+15, r, fmt.Sprintf("%3d", m.vol), cosmosFg(mustHex(th.Text)))
	m.addZone(vx+4, r, 10, 1, "vol", 0, "")
	if full {
		c.put(vx+vw+3, r, state, cosmosBold(scol))
	}
	if queue != "" {
		col := mustHex(th.Dim)
		if m.wv.on {
			col = th.A
		}
		note := trunc(queue, w-2)
		c.putC(x, r+1, w, note, cosmosFg(col))
		m.addNowLink(x+max(0, (w-runewidth.StringWidth(note))/2), r+1, note, "playingQueue")
	}
}

// ---------------- header ----------------

func cosmosHeader(c *cosmosCanvas, m *model, W int) {
	gl := cosmosGl()
	c.put(1, 0, gl.stars[1], cosmosFg(th.B))
	n := c.ansi(3, 0, grad("BLANKCLOUD", th.A, th.B), W-4)
	if W >= 76 {
		c.put(3+n+2, 0, "observatory", cosmosFg(mustHex(th.Dim)))
		c.put(3+n+15, 0, gl.stars[0]+" "+th.Name, cosmosFg(mustHex(th.Deep)))
	}
	clock := time.Now().Format("15:04")
	state, scol := cosmosState(m)
	r := state + "   " + clock
	rx := W - runewidth.StringWidth(r) - 1
	if rx > 3+n+2 {
		c.put(rx, 0, state, cosmosFg(scol))
		c.put(W-1-len(clock), 0, clock, cosmosFg(mustHex(th.Text)))
	}
}

// ---------------- the screens ----------------

func viewCosmos(m *model, W, H int) string {
	c := newCosmosCanvas(W, H)
	t := cosmosClock()
	l1, l2 := m.footerLines(0, H-2, H-1, W)
	c.ansi(0, H-2, l1, W)
	c.ansi(0, H-1, l2, W)

	top := 0
	if H >= 20 {
		top = 1
	}
	bh := H - 2 - top
	switch {
	case m.karaoke && !m.settings && !m.help:
		m.addArea("vol", 0, 0, W, H)
		cosmosKaraoke(c, m, W, H-2, t)
	case m.help:
		if H < 30 { // every row counts: no header
			top, bh = 0, H-2
		} else {
			cosmosHeader(c, m, W)
		}
		m.addArea("vol", 0, 0, W, H)
		cosmosHelp(c, m, 0, top, W, bh, t)
	case m.settings:
		if top > 0 {
			cosmosHeader(c, m, W)
		}
		lw := max(27, min(64, W*38/100))
		m.addArea("vol", 0, 0, lw, H)
		m.addArea("set", lw, 0, W-lw, H-2)
		cosmosNow(c, m, 0, top, lw, bh)
		c.frame(lw, top, W-lw, bh, cosmosFrame{title: "SETTINGS", focus: true}, t)
		c.panel(lw+2, top+1, W-lw-4, bh-2, m.panelSettings(lw+2, top+1, W-lw-4, bh-2))
	default:
		if top > 0 {
			cosmosHeader(c, m, W)
		}
		cosmosMain(c, m, top, W, bh, t)
	}
	c.meteor(t)
	c.flushDust()
	c.sky(t)
	return strings.Join(c.lines(), "\n")
}

// cosmosLists draws the two instrument panels: playlists in px, py, pw × ph and
// tracks in tx, ty, tw × th (frames included)
func cosmosLists(c *cosmosCanvas, m *model, px, py, pw, ph, tx, ty, tw, tH int, t float64) {
	rows := ph - 2
	inst := 0 // room left under the playlists: a small telemetry instrument
	if n := len(m.lists()); rows-7 >= max(5, n+1) && pw >= 22 {
		inst = 6
	}
	rows -= inst
	pl := m.panelPlaylists(px+1, py+1, pw-2, rows)
	fy, fh := cosmosThumb(m.plOff, len(m.lists()), rows)
	c.frame(px, py, pw, ph, cosmosFrame{title: "PLAYLISTS", focus: m.focus == 0 && m.input != inAddTo,
		info: strconv.Itoa(len(m.lists())), thumbY: fy, thumbH: fh}, t)
	c.panel(px+1, py+1, pw-2, rows, pl)
	if inst > 0 {
		cosmosTelemetry(c, m, px+1, py+1+rows, pw-2)
	}

	rows = tH - 2
	title, tr := m.panelTracks(tx+1, ty+1, tw-2, rows)
	f := cosmosFrame{title: title, focus: m.focus == 1 || m.input == inAddTo}
	if cur := m.curList(); cur != nil && m.input != inAddTo && len(cur.Tracks) > 0 {
		f.info = fmt.Sprintf("%02d/%02d", min(len(cur.Tracks), m.trCur+1), len(cur.Tracks))
		if d := listDur(cur.Tracks); d != "" {
			f.info = d + " · " + f.info
		}
		if head := len(m.viewListHead(cur, tw-2, rows+2)); head == 0 {
			f.thumbY, f.thumbH = cosmosThumb(m.trOff, len(cur.Tracks), rows)
		}
	}
	c.frame(tx, ty, tw, tH, f, t)
	c.panel(tx+1, ty+1, tw-2, rows, tr)
}

// cosmosTelemetry: six rows of readouts under the playlists — a spectrum of the
// visualizer bands and the numbers of the orbit
func cosmosTelemetry(c *cosmosCanvas, m *model, x, y, w int) {
	gl := cosmosGl()
	line, dim, text := cosmosFg(cosmosMix(th.C, 0.74)), cosmosFg(mustHex(th.Dim)), cosmosFg(mustHex(th.Text))
	for i := 1; i < w-1; i++ {
		c.put(x+i, y, gl.h, line)
	}
	c.put(x+2, y, " ", "")
	c.put(x+3, y, gl.stars[3], cosmosFg(cosmosMix(th.B, 0.8)))
	c.put(x+4, y, " TELEMETRY ", dim)
	if w >= 26 {
		c.put(x+w-6, y, " ", "")
		c.put(x+w-5, y, gl.stars[0], cosmosFg(cosmosMix(th.B, 0.8)))
		c.put(x+w-4, y, " ", "")
	}
	live := m.nowPlaying() != nil
	if ow := min(w-4, 24); eqMode(m.cfg) == eqOrb && ow >= 12 { // the Pulsar takes the whole board: a small star with its own satellites
		sk := &orbSkin{a: th.A, b: th.B, c: th.C, bg: cosmosBG}
		for j, ln := range m.viewOrbSkin(ow, 5, sk) {
			for i, cl := range orbParse(ln) {
				if cl.r != ' ' {
					c.put(x+(w-ow)/2+i, y+1+j, string(cl.r), cl.sgr)
				}
			}
		}
		return
	}
	// the spectrum, two rows high
	nb := min(w-4, 32)
	lv := len(G.EQ) - 1
	bx := x + (w-nb)/2
	for i := 0; i < nb; i++ {
		k := float64(i) / float64(max(1, nb-1))
		v := 0.0
		if live {
			v = cosmosBand(m, k)
		}
		steps := int(v*float64(2*lv) + 0.5)
		lo, hi := min(lv, steps), max(0, steps-lv)
		if lo == 0 && G.EQ[0] == ' ' {
			c.put(bx+i, y+2, "·", cosmosFg(mustHex(th.Deep)))
		} else {
			c.put(bx+i, y+2, string(G.EQ[lo]), cosmosFg(lerp3(th.C, th.A, k)))
		}
		if hi > 0 || G.EQ[0] != ' ' {
			if hi == 0 {
				continue
			}
			c.put(bx+i, y+1, string(G.EQ[hi]), cosmosFg(lerp3(th.A, th.B, k)))
		}
	}
	orbit, period := "--", fmtDur(m.dur)
	if live && m.dur > 0 {
		orbit = fmt.Sprintf("%.1f%%", 100*cosmosClamp01(m.pos/m.dur))
	}
	deg := int(math.Mod(m.angle, 2*math.Pi)/(2*math.Pi)*360+360) % 360
	for i, r := range [][2]string{{"orbit", orbit}, {"period", period}, {"phase", fmt.Sprintf("%03d", deg)}} {
		c.put(x+2, y+3+i, r[0], dim)
		c.put(x+w-2-runewidth.StringWidth(r[1]), y+3+i, r[1], text)
		for dx := x + 3 + len(r[0]); dx < x+w-3-runewidth.StringWidth(r[1]); dx += 2 {
			c.put(dx, y+3+i, "·", cosmosFg(mustHex(th.Deep)))
		}
	}
}

func cosmosMain(c *cosmosCanvas, m *model, top, W, bh int, t float64) {
	H := c.h
	if W >= 100 { // playlists | planet | tracks
		L := max(24, min(34, W*22/100))
		R := max(36, min(84, W*35/100))
		C := W - L - R
		m.addArea("pl", 0, 0, L, H)
		m.addArea("vol", L, 0, C, H)
		m.addArea("tr", L+C, 0, R, H)
		cosmosLists(c, m, 0, top, L, bh, L+C, top, R, bh, t)
		cosmosNow(c, m, L+1, top, C-2, bh)
		return
	}
	// narrow window: the planet on the left, both panels stacked on the right
	nw := max(27, min(44, W*42/100))
	rw := W - nw
	plH := max(5, min(10, bh/3))
	m.addArea("vol", 0, 0, nw, H)
	m.addArea("pl", nw, 0, rw, top+plH)
	m.addArea("tr", nw, top+plH, rw, H-top-plH)
	cosmosLists(c, m, nw, top, rw, plH, nw, top+plH, rw, bh-plH, t)
	cosmosNow(c, m, 0, top, nw, bh)
}

func cosmosHelp(c *cosmosCanvas, m *model, x, y, w, h int, t float64) {
	compact := func(in []string) (out []string) {
		for _, l := range in {
			if strings.TrimSpace(cosmosStrip(l)) != "" {
				out = append(out, l)
			}
		}
		return out
	}
	// a window in the middle of the sky, as big as the text needs
	fw := min(w, max(60, min(108, w*4/5)))
	iw, rows := fw-4, h-2
	lines := m.helpLines(iw)
	if len(lines) > rows {
		lines = compact(lines)
	}
	cols, cw := 1, iw
	if len(lines) > rows && w >= 124 { // still too long: two columns
		fw = min(w, 150)
		iw = fw - 4
		cols, cw = 2, (iw-2)/2
		lines = m.helpLines(cw)
		if len(lines) > 2*rows {
			lines = compact(lines)
		}
	}
	per := min(rows, (len(lines)+cols-1)/cols)
	fh := per + 2
	fx, fy := x+(w-fw)/2, y+(h-fh)/2
	c.frame(fx, fy, fw, fh, cosmosFrame{title: "HELP", focus: true}, t)
	for i, l := range lines {
		if i/per >= cols {
			break
		}
		c.ansi(fx+2+(i/per)*(cw+2), fy+1+i%per, l, cw)
	}
}

// cosmosStrip removes the color codes (for measuring what a ready line says)
func cosmosStrip(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			continue
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

// ---------------- karaoke: the star crawl ----------------

// cosmosBig draws rasterized text rows as half-blocks from row y, at most maxRows; returns the rows used
func cosmosBig(c *cosmosCanvas, rows []bigRow, x, y, w, maxRows int, a, b [3]float64, k float64) int {
	used := 0
	for _, br := range rows {
		n := br.alpha.Bounds().Dy() / 2
		for r := 0; r < n && used < maxRows; r++ {
			for cx := 0; cx < w; cx++ {
				a1 := float64(br.alpha.AlphaAt(cx, r*2).A) / 255
				a2 := float64(br.alpha.AlphaAt(cx, r*2+1).A) / 255
				if a1 < 0.1 && a2 < 0.1 {
					continue
				}
				col := lerp3(a, b, float64(cx)/float64(max(1, w-1)))
				c.half(x+cx, y+used, cosmosMix(col, a1*k), cosmosMix(col, a2*k), true, true)
			}
			used++
		}
	}
	return used
}

func cosmosBigRows(rows []bigRow) int {
	n := 0
	for _, br := range rows {
		n += br.alpha.Bounds().Dy() / 2
	}
	return n
}

func cosmosKaraoke(c *cosmosCanvas, m *model, W, H int, t float64) {
	gl := cosmosGl()
	np := m.nowPlaying()
	beat := cosmosBeat(m)
	text, dim := mustHex(th.Text), mustHex(th.Dim)

	// the deck under the horizon: seek bar and buttons
	hb := 1
	if H >= 34 {
		hb = 3
	} else if H >= 20 {
		hb = 2
	}
	deckY := H - 2
	sx := 0
	if W >= 90 {
		sx = W / 8
	}
	cosmosSeek(c, m, sx, deckY, W-2*sx)
	btns := []cosmosBtn{{G.Prev, "prev", false}, cosmosPlayBtn(m), {G.Next, "next", false}, {"♥", "like", cosmosLiked(m)}, cosmosRepBtn(m)}
	if W >= 76 {
		btns = append(btns, cosmosBtn{G.Shuf + " shuf", "shuffle", m.shuffle}, cosmosBtn{G.Wave + " wave", "wave", m.wv.on})
	}
	cosmosButtons(c, m, 0, deckY+1, W, btns)
	if W >= 100 {
		c.put(W-9, deckY+1, fmt.Sprintf("vol %3d", m.vol), cosmosFg(dim))
	}

	// the glowing horizon: the limb of a world below
	hy := deckY - hb
	lineAt := float64(2*hb-2) + 0.5 // sub-pixel row of the horizon line
	hot := lerp3(th.A, [3]float64{255, 255, 255}, 0.55)
	for cx := 0; cx < W; cx++ {
		u := (float64(cx) + 0.5 - float64(W)/2) / (float64(W) / 2)
		edge := 0.25 + 0.75*math.Pow(1-u*u, 1.5)
		glowC := lerp3(th.B, th.A, 1-math.Abs(u))
		for r := 0; r < hb; r++ {
			var cols [2][3]float64
			var has [2]bool
			for s := 0; s < 2; s++ {
				d := float64(r*2+s) + 0.5 - lineAt
				var a float64
				var col [3]float64
				switch {
				case d == 0:
					col, a = lerp3(glowC, hot, edge), (0.72+0.28*beat)*edge+0.12
				case d < 0:
					col, a = glowC, math.Exp(d/(0.75*float64(hb)))*(0.5+0.4*beat)*edge
				default:
					col, a = th.C, 0.3*edge
				}
				cols[s], has[s] = cosmosMix(col, cosmosClamp01(a)), a >= 0.05
			}
			c.half(cx, hy+r, cols[0], cols[1], has[0], has[1])
		}
	}

	// header: what plays, what the arrows do
	title := T("silence")
	if np != nil {
		title = sanitize(np.Title)
		if np.Artist != "" {
			title += " — " + sanitize(np.Artist)
		}
	}
	var l *lyrics
	if np != nil {
		l = m.lyr[trackKey(*np)]
	}
	hint := "↑↓ " + T("lyrSizeHint")
	if l != nil && len(l.lines) > 0 && !l.synced {
		hint = T("lyricsPlain") + " · " + hint
	}
	hw := runewidth.StringWidth(hint)
	c.put(1, 0, G.Note, cosmosFg(th.B))
	shown := trunc(title, W-hw-8)
	c.put(3, 0, shown, cosmosBold(th.A))
	c.put(W-hw-1, 0, hint, cosmosFg(dim))
	if np != nil { // "title — artist": the title shows the track, the artist opens the page
		sw := runewidth.StringWidth(shown)
		tw := min(sw, runewidth.StringWidth(sanitize(np.Title)))
		m.addZone(3, 0, tw, 1, "song", 0, "")
		if np.Artist != "" && sw > tw+3 {
			m.addZone(3+tw+3, 0, sw-tw-3, 1, "artist", 0, "")
		}
	}

	// the crawl area and the small planet in the corner
	top, bot := 1, hy // rows [top, bot)
	ch := bot - top
	if ch < 3 {
		return
	}
	sh := max(3, min(12, ch*2/5))
	sw := min(W/4, sh*4)
	px, py, pw, ph := cosmosScene(c, m, W-sw-1, top, sw, sh)
	m.addZone(px, py, pw, ph, "btn", 0, "play") // click the planet = pause / play

	mid := W / 2
	hwTop, hwBot := max(7, W/9), W/2-2
	half := func(y int) int {
		k := cosmosClamp01(float64(y-top) / float64(max(1, ch-1)))
		return hwTop + int(float64(hwBot-hwTop)*k+0.5)
	}
	// the rails of the perspective, running to the vanishing point
	railL, railR := "╱", "╲"
	if legacyConsole {
		railL, railR = "/", "\\"
	}
	for y := top + 1; y < bot; y++ {
		k := float64(y-top) / float64(max(1, ch-1))
		col := cosmosMix(lerp3(th.C, th.B, 0.25), 0.2+0.55*k*k)
		c.plot(mid-half(y)-1, y, railL, col)
		c.plot(mid+half(y)+1, y, railR, col)
	}
	c.put(mid, top, gl.stars[1], cosmosBold(lerp3(th.A, [3]float64{255, 255, 255}, 0.5)))
	if W >= 70 {
		c.put(mid-2, top, gl.stars[0], cosmosFg(cosmosMix(th.A, 0.5)))
		c.put(mid+2, top, gl.stars[0], cosmosFg(cosmosMix(th.A, 0.5)))
	}

	curY := top + ch*66/100
	note := ""
	switch {
	case np == nil:
		note = T("karaokeIdle")
	case l == nil:
		note = spinner() + " " + T("lyricsLoading")
	case len(l.lines) == 0:
		note = T("lyricsNone")
	}
	if note != "" {
		c.putC(0, curY, W, trunc(note, W-4), cosmosFg(text))
		if curY+2 < bot {
			c.putC(0, curY+2, W, trunc(Tf("karaokeHint", keyLabel(bindings["karaoke"])), W-4), cosmosFg(dim))
		}
		return
	}

	cur := l.current(m.pos, m.dur)
	ci := max(0, cur)
	line := func(i int) string {
		if i < 0 || i >= len(l.lines) {
			return ""
		}
		if s := strings.TrimSpace(l.lines[i].text); s != "" {
			return sanitize(s)
		}
		return "♪"
	}
	spaced := func(s string) string { return strings.Join(strings.Split(s, ""), " ") }
	// one text row of the crawl, centered, cut to the width of the road there
	row := func(y int, s string, wide bool, sgr string) {
		if y < top || y >= bot || s == "" {
			return
		}
		mw := 2*half(y) - 2
		if wide && runewidth.StringWidth(s)*2-1 <= mw {
			s = spaced(s)
		}
		c.putC(mid-mw/2, y, mw, trunc(s, mw), sgr)
	}

	size := lyrSize(m.cfg)
	roomy := ch >= 14
	gap := 0
	if roomy && size > 1 {
		gap = 1
	}
	// the line being sung: the widest and brightest, near the lower third
	a, b := th.A, th.B
	if cur < 0 {
		a, b = cosmosMix(th.A, 0.55), cosmosMix(th.B, 0.55)
	}
	var face font.Face
	bw := 2*hwBot - 2
	if size >= 3 {
		room := max(2, ch*45/100)
		if size == 4 {
			room = max(2, ch*62/100)
		}
		px := max(10, min(18, ch*3/10)) // bigger windows: bigger letters
		if size == 4 {
			px = max(14, min(26, ch*9/20))
		}
		face = fitFace(line(ci), px/2*2, bw, room)
		if face == nil {
			size = 2
		}
	}
	blockTop, blockH := curY, 1
	if face != nil {
		rows := bigText(face, line(ci), bw)
		blockH = cosmosBigRows(rows)
		blockTop = max(top+2, min(bot-blockH-1, curY-blockH/2))
		cosmosBig(c, rows, mid-bw/2, blockTop, bw, bot-blockTop, a, b, 1)
	} else {
		blockTop = min(curY, bot-2)
		s := line(ci)
		mw := W - 4 // the line being sung is never cut by the road
		if size == 2 && runewidth.StringWidth(s)*2-1 <= mw {
			s = spaced(s)
		}
		s = trunc(s, mw)
		c.ansi(mid-runewidth.StringWidth(s)/2, blockTop, grad(s, a, b), mw)
	}

	// the lines already sung rise toward the vanishing point: smaller, closer, dimmer
	y := blockTop - 1 - gap
	for k := 1; y > top; k++ {
		s := line(ci - k)
		if ci-k < 0 {
			break
		}
		fade := math.Max(0.13, 0.74-0.115*float64(k-1))
		col := cosmosMix(lerp3(text, th.A, 0.3), fade)
		if size == 4 && k == 1 && y-8 > top && roomy {
			if mf := fitFace(s, 8, 2*half(y)-6, 6); mf != nil {
				rows := bigText(mf, s, 2*half(y)-6)
				n := cosmosBigRows(rows)
				cosmosBig(c, rows, mid-(2*half(y)-6)/2, y-n+1, 2*half(y)-6, n, lerp3(text, th.A, 0.3), lerp3(text, th.B, 0.3), 0.6)
				y -= n + gap
				continue
			}
		}
		row(y, s, size >= 3 && k == 1, cosmosFg(col))
		y--
		if k <= 2 {
			y -= gap
		}
	}
	// the lines to come wait between the horizon and the current one
	y = blockTop + blockH + gap
	ahead := 2
	if size == 1 {
		ahead = 3
	}
	for k := 1; y < bot && k <= ahead; k++ {
		if ci+k >= len(l.lines) {
			break
		}
		fade := math.Max(0.2, 0.62-0.2*float64(k-1))
		row(y, line(ci+k), size >= 3 && k == 1, cosmosFg(cosmosMix(text, fade)))
		y++
		if k == 1 {
			y += gap
		}
	}
}
