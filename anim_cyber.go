package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

// The "cyber" greeting and farewell.
//
//	greeting · jack in     — code rain (hex, ASCII, blocks) and glitch blocks, the logo
//	                         decrypts out of noise with a chromatic split, LINK ESTABLISHED
//	                         and the greeting, then the interface materializes in
//	                         jittering horizontal slices
//	farewell · signal loss — the interface tears into slices that slide apart, static,
//	                         CONNECTION TERMINATED and the goodbye, cut to black
//
// Everything is driven by the progress t, so a squeezed farewell (window closed
// with X) plays the same film faster.
const (
	cyberIntroDur = 2900 * time.Millisecond
	cyberOutroDur = 1900 * time.Millisecond
)

// the two signature colors of the style
var (
	cyberAnimAcid = [3]float64{252, 238, 10}
	cyberAnimHot  = [3]float64{255, 0, 110}
)

const (
	cyberAnimIntroEnd = 0.96 // from here the greeting is exactly the interface
	cyberAnimSliceIn  = 0.08 // how long one slice takes to settle (greeting)
	cyberAnimSliceOut = 0.30 // how long one slice takes to slide away (farewell)
	cyberAnimCut      = 0.88 // the farewell cuts to black here
)

var (
	cyberAnimHex   = []rune("0123456789ABCDEF")
	cyberAnimSym   = []rune("<>/\\[]{}#$%&*+=-:;|!?")
	cyberAnimBlk   = []rune("░▒▓█▄▀▌▐■")
	cyberAnimNoise = []rune("░▒▓░▒·:.-=+*")
)

// cyberAnimHash: a fixed pseudo-random number 0…1 for three integers
func cyberAnimHash(a, b, c int64) float64 {
	h := uint64(a)*0x9E3779B97F4A7C15 ^ uint64(b)*0xC2B2AE3D27D4EB4F ^ uint64(c)*0x165667B19E3779F9
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	h *= 0x94D049BB133111EB
	h ^= h >> 29
	return float64(h>>11) / float64(uint64(1)<<53)
}

// cyberAnimGlyph: a code glyph for a random number — mostly hex, some symbols, a few blocks
func cyberAnimGlyph(v float64) rune {
	k := v * 100
	i := int(v * 7919)
	switch {
	case k < 62:
		return cyberAnimHex[i%len(cyberAnimHex)]
	case k < 88:
		return cyberAnimSym[i%len(cyberAnimSym)]
	}
	return cyberAnimBlk[i%len(cyberAnimBlk)]
}

// ---------- interface lines as cells ----------

// cyberAnimCell: one screen cell; w = 2 for a wide rune, 0 for its second half
type cyberAnimCell struct {
	s   string
	sgr string
	w   int
}

// cyberAnimParse splits a ready ANSI line into cells, each with the colors active on it
func cyberAnimParse(line string) []cyberAnimCell {
	var out []cyberAnimCell
	cur := ""
	rs := []rune(line)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == 0x1b {
			if i+1 < len(rs) && rs[i+1] == '[' {
				j := i + 2
				for j < len(rs) && (rs[j] < 0x40 || rs[j] > 0x7e) {
					j++
				}
				if j < len(rs) && rs[j] == 'm' {
					p := string(rs[i+2 : j])
					switch {
					case p == "" || p == "0":
						cur = ""
					case strings.HasPrefix(p, "0;"):
						cur = string(rs[i : j+1])
					default:
						cur += string(rs[i : j+1])
					}
				}
				i = j
			}
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		switch w := runewidth.RuneWidth(r); {
		case w <= 0:
			if n := len(out); n > 0 && out[n-1].w > 0 {
				out[n-1].s += string(r)
			}
		case w == 1:
			out = append(out, cyberAnimCell{string(r), cur, 1})
		default:
			out = append(out, cyberAnimCell{string(r), cur, 2}, cyberAnimCell{"", cur, 0})
		}
	}
	return out
}

// cyberAnimSceneRow: one row of the scene canvas as cells
func cyberAnimSceneRow(cv *acanvas, y int) []cyberAnimCell {
	row := make([]cyberAnimCell, cv.w)
	for x := 0; x < cv.w; x++ {
		c := cv.c[y*cv.w+x]
		if c.r == ' ' && !c.hasBg {
			row[x] = cyberAnimCell{" ", "", 1}
			continue
		}
		sgr := "\x1b[38;2;" + anNums(c.fg)
		if c.hasBg {
			sgr += ";48;2;" + anNums(c.bg)
		}
		row[x] = cyberAnimCell{string(c.r), sgr + "m", 1}
	}
	return row
}

// cyberAnimJoin turns cells back into an ANSI line
func cyberAnimJoin(row []cyberAnimCell) string {
	var sb strings.Builder
	last := ""
	for _, c := range row {
		if c.w == 0 {
			continue
		}
		if c.sgr != last {
			if last != "" {
				sb.WriteString("\x1b[0m")
			}
			sb.WriteString(c.sgr)
			last = c.sgr
		}
		sb.WriteString(c.s)
	}
	if last != "" {
		sb.WriteString("\x1b[0m")
	}
	return sb.String()
}

// cyberAnimTint pulls the text colors of a line toward tint (amt) and fades
// everything toward the background (k = 1 full, 0 gone)
func cyberAnimTint(s string, tint [3]float64, amt, k float64) string {
	k = clamp01(k)
	if amt <= 0.001 && k >= 0.999 {
		return s
	}
	return sgrColor.ReplaceAllStringFunc(s, func(m string) string {
		p := sgrColor.FindStringSubmatch(m)
		var c [3]float64
		for i := 0; i < 3; i++ {
			v, _ := strconv.Atoi(p[2+i])
			c[i] = float64(v)
		}
		if p[1] == "38" {
			c = lerp3(c, tint, clamp01(amt))
		}
		return p[1] + ";2;" + anNums(lerp3(animBG, c, k))
	})
}

// cyberAnimShift lays an interface line over a scene row, moved off cells sideways
// (the vacated part shows the scene), with a share of its glyphs replaced by noise
func cyberAnimShift(scene []cyberAnimCell, line string, off int, noise float64, fr, y int64) string {
	cw := len(scene)
	src := cyberAnimParse(line)
	blank := cyberAnimCell{" ", "", 1}
	for i := 0; i < len(src); i++ {
		c := src[i]
		x := i + off
		switch c.w {
		case 2:
			if x >= 0 && x+1 < cw {
				scene[x], scene[x+1] = c, src[i+1]
			} else {
				if x >= 0 && x < cw {
					scene[x] = blank
				}
				if x+1 >= 0 && x+1 < cw {
					scene[x+1] = blank
				}
			}
			i++
		case 1:
			if x < 0 || x >= cw {
				continue
			}
			if noise > 0 && c.s != " " && cyberAnimHash(fr, y, int64(i)) < noise {
				c.s = string(cyberAnimGlyph(cyberAnimHash(fr+3, y, int64(i))))
			}
			scene[x] = c
		}
	}
	return cyberAnimJoin(scene)
}

// cyberAnimSlice: a horizontal band of rows that moves as one piece
type cyberAnimSlice struct {
	y0, y1 int     // rows y0 … y1-1
	r      float64 // its own random number
	dir    int     // -1 left, +1 right
}

func cyberAnimSlices(seed int64, H int) []cyberAnimSlice {
	var out []cyberAnimSlice
	maxH := 1 + H/12
	for y, i := 0, int64(0); y < H; i++ {
		h := 1 + int(cyberAnimHash(seed, i, 11)*float64(maxH+1))
		h = min(h, H-y)
		dir := 1
		if i%2 == 0 {
			dir = -1
		}
		if cyberAnimHash(seed, i, 12) < 0.2 {
			dir = -dir
		}
		out = append(out, cyberAnimSlice{y, y + h, cyberAnimHash(seed, i, 13), dir})
		y += h
	}
	return out
}

// ---------- the scene ----------

// cyberAnimRain: columns of falling code; inside the box (x0,y0,x1,y1) it is dimmed by boxK
func cyberAnimRain(cv *acanvas, seed int64, el float64, fr int64, alpha float64, bx0, by0, bx1, by1 int, boxK float64) {
	if alpha <= 0.02 {
		return
	}
	W, H := cv.w, cv.h
	for x := 0; x < W; x++ {
		X := int64(x)
		if cyberAnimHash(seed, X, 1) > 0.62 {
			continue
		}
		speed := (9 + 20*cyberAnimHash(seed, X, 2)) * math.Max(1, float64(H)/24)
		ln := 3 + int(cyberAnimHash(seed, X, 3)*float64(H)*0.55)
		cycle := H + ln + int(cyberAnimHash(seed, X, 4)*float64(H))
		head := int(el*speed+cyberAnimHash(seed, X, 5)*float64(cycle))%cycle - 1
		hot := cyberAnimHash(seed, X, 6) < 0.07 // a rare magenta column
		for i := 0; i < ln; i++ {
			y := head - i
			if y < 0 || y >= H {
				continue
			}
			k := 1 - float64(i)/float64(ln)
			al := alpha * (0.12 + 0.88*math.Pow(k, 1.3))
			if x >= bx0 && x < bx1 && y >= by0 && y < by1 {
				al *= boxK
			}
			if al < 0.05 {
				continue
			}
			col := lerp3(th.C, th.A, k)
			if hot {
				col = lerp3(th.C, cyberAnimHot, k)
			}
			if i == 0 {
				col = lerp3(col, white, 0.75)
				if cyberAnimHash(seed, X, 7) < 0.12 {
					col = cyberAnimAcid
				}
			}
			// glyphs mutate slowly, each cell at its own pace
			g := cyberAnimGlyph(cyberAnimHash(X, int64(y), (fr+int64(cyberAnimHash(X, int64(y), 9)*5))/5))
			cv.set(x, y, g, anFade(col, al))
		}
	}
}

// cyberAnimBlocks: glitch blocks that jump around every couple of frames
func cyberAnimBlocks(cv *acanvas, seed, fr int64, k float64, bx0, by0, bx1, by1 int, keepBox bool) {
	if k <= 0.02 {
		return
	}
	W, H := cv.w, cv.h
	b := fr / 2
	n := 2 + W*H/650
	for i := 0; i < n; i++ {
		I := int64(i)
		if cyberAnimHash(seed+b, I, 21) > k*0.8 {
			continue
		}
		w := 3 + int(cyberAnimHash(seed+b, I, 22)*float64(W)/6)
		h := 1 + int(cyberAnimHash(seed+b, I, 23)*(1+float64(H)/20))
		x0 := int(cyberAnimHash(seed+b, I, 24) * float64(W))
		y0 := int(cyberAnimHash(seed+b, I, 25) * float64(H))
		kind := int(cyberAnimHash(seed+b, I, 26) * 10)
		for y := y0; y < y0+h && y < H; y++ {
			for x := x0; x < x0+w && x < W; x++ {
				if keepBox && x >= bx0 && x < bx1 && y >= by0 && y < by1 {
					continue
				}
				switch {
				case kind < 3: // a hot solid tear
					cv.set(x, y, cyberAnimBlk[(int(I)+y)%3], anFade(cyberAnimHot, 0.55*k))
				case kind < 5: // a hex dump
					g := cyberAnimHex[int(cyberAnimHash(b, int64(x), int64(y))*16)]
					if (x-x0)%3 == 2 {
						g = ' '
					}
					cv.set(x, y, g, anFade(cyberAnimAcid, 0.6*k))
				case kind < 8: // a theme bar
					cv.set(x, y, '▀', anFade(th.B, 0.5*k))
				default:
					cv.set(x, y, '░', anFade(th.A, 0.6*k))
				}
			}
		}
	}
}

// cyberAnimStatic: TV snow of density dens plus a few horizontal tear bars
func cyberAnimStatic(cv *acanvas, seed, fr int64, dens float64) {
	if dens <= 0.002 {
		return
	}
	W, H := cv.w, cv.h
	dim, txt := mustHex(th.Dim), mustHex(th.Text)
	for y := 0; y < H; y++ {
		// the snow comes in bands: some rows are thicker
		rowK := 0.4 + 1.6*cyberAnimHash(seed+fr/2, int64(y), 31)
		for x := 0; x < W; x++ {
			v := cyberAnimHash(fr, int64(x), int64(y)+seed%977)
			if v > dens*rowK {
				continue
			}
			u := cyberAnimHash(fr+1, int64(x), int64(y))
			cv.set(x, y, cyberAnimNoise[int(u*float64(len(cyberAnimNoise)))], anFade(lerp3(dim, txt, u*u), 0.35+0.65*u))
		}
	}
	bars := 1 + H/10
	for i := 0; i < bars; i++ {
		I := int64(i)
		if cyberAnimHash(seed+fr, I, 32) > dens*6 {
			continue
		}
		y := int(cyberAnimHash(seed+fr, I, 33) * float64(H))
		x0 := int(cyberAnimHash(seed+fr, I, 34) * float64(W))
		w := W/6 + int(cyberAnimHash(seed+fr, I, 35)*float64(W)/2)
		col := th.C
		if i%3 == 0 {
			col = cyberAnimHot
		}
		g := []rune("▀▄─")[i%3]
		for x := x0; x < x0+w && x < W; x++ {
			cv.set(x, y, g, anFade(col, 0.75))
		}
	}
}

// cyberAnimFont: a 3 × 5 pixel font for the big farewell line (same build as the logo)
var cyberAnimFont = map[rune][5]string{
	'C': {"###", "#..", "#..", "#..", "###"}, 'O': {"###", "#.#", "#.#", "#.#", "###"},
	'N': {"###", "#.#", "#.#", "#.#", "#.#"}, 'E': {"###", "#..", "##.", "#..", "###"},
	'T': {"###", ".#.", ".#.", ".#.", ".#."}, 'I': {"###", ".#.", ".#.", ".#.", "###"},
	'R': {"##.", "#.#", "##.", "#.#", "#.#"}, 'M': {"#.#", "###", "###", "#.#", "#.#"},
	'A': {"###", "#.#", "###", "#.#", "#.#"}, 'D': {"##.", "#.#", "#.#", "#.#", "##."},
}

// cyberAnimWordBits: a word in the pixel font as rows of sub-pixels
func cyberAnimWordBits(word string) [][]bool {
	b := make([][]bool, 5)
	for _, r := range word {
		g, ok := cyberAnimFont[r]
		for y := 0; y < 5; y++ {
			if !ok { // a space
				b[y] = append(b[y], false, false, false)
				continue
			}
			for _, c := range g[y] {
				b[y] = append(b[y], c == '#')
			}
			b[y] = append(b[y], false)
		}
	}
	for y := range b {
		b[y] = b[y][:max(0, len(b[y])-1)]
	}
	return b
}

// cyberAnimLogoBits: the logo as 40 × 6 sub-pixels (a cell of the small logo = two of them)
func cyberAnimLogoBits() [][]bool {
	b := make([][]bool, 6)
	for y := range b {
		b[y] = make([]bool, logoW)
	}
	for _, c := range logoCells() {
		if c.x < 0 || c.x >= logoW || c.y < 0 || c.y > 2 {
			continue
		}
		switch c.r {
		case '█':
			b[c.y*2][c.x], b[c.y*2+1][c.x] = true, true
		case '▀':
			b[c.y*2][c.x] = true
		case '▄':
			b[c.y*2+1][c.x] = true
		}
	}
	return b
}

// cyberAnimBig draws a sub-pixel bitmap s times enlarged at (x0, y0), colored ca → cb.
// Each cell first shows noise and then resolves (cells resolve between t0 and t1,
// left to right with a random spread); ghosts g1 and g2 stand d cells to the sides.
func cyberAnimBig(cv *acanvas, bits [][]bool, seed, fr int64, x0, y0, s int, t, t0, t1, alpha float64, d int, tear bool, ca, cb, g1, g2 [3]float64) {
	if alpha <= 0.02 || len(bits) == 0 {
		return
	}
	sub := len(bits) * s
	lw, lh := len(bits[0])*s, (sub+1)/2
	lit := func(X, sy int) bool {
		if X < 0 || X >= lw || sy < 0 || sy >= sub {
			return false
		}
		return bits[sy/s][X/s]
	}
	thr := func(X, Y int) float64 {
		return t0 + (t1-t0)*(0.55*float64(X)/float64(lw)+0.45*cyberAnimHash(seed, int64(X), int64(Y)+500))
	}
	// a band of rows torn sideways for a frame
	shift := func(Y int) int {
		if !tear {
			return 0
		}
		v := cyberAnimHash(seed+fr/2, int64(Y/max(1, s)), 41)
		if v < 0.04 {
			return (1 + s) * (1 - 2*(int(v*1000)%2))
		}
		return 0
	}
	const win = 0.09 // how long a cell stays noise before it resolves
	for Y := 0; Y < lh; Y++ {
		sh := shift(Y)
		for X := 0; X < lw; X++ {
			if t >= thr(X, Y)-win {
				x, y := x0+X+sh, y0+Y
				if x >= 0 && x < cv.w && y >= 0 && y < cv.h {
					cv.c[y*cv.w+x] = acell{r: ' '}
				}
			}
		}
	}
	if d > 0 { // the chromatic split
		for Y := 0; Y < lh; Y++ {
			sh := shift(Y)
			for X := 0; X < lw; X++ {
				if t < thr(X, Y) {
					continue
				}
				for half := 0; half < 2; half++ {
					if !lit(X, Y*2+half) {
						continue
					}
					cv.px(x0+X+sh-d, (y0+Y)*2+half, anFade(g1, 0.7*alpha))
					cv.px(x0+X+sh+d, (y0+Y)*2+half, anFade(g2, 0.6*alpha))
				}
			}
		}
	}
	sweep := (t - t1) / 0.16 * float64(lw+16) // a light sweep right after the decryption
	for Y := 0; Y < lh; Y++ {
		sh := shift(Y)
		for X := 0; X < lw; X++ {
			th0 := thr(X, Y)
			if t < th0-win {
				continue
			}
			x, y := x0+X+sh, y0+Y
			top, bot := lit(X, Y*2), lit(X, Y*2+1)
			if t < th0 { // still encrypted
				if !top && !bot && cyberAnimHash(seed+fr/2, int64(X), int64(Y)+700) > 0.3 {
					continue
				}
				v := cyberAnimHash(fr, int64(X), int64(Y)+900)
				col := lerp3(th.C, th.A, v)
				if v < 0.08 {
					col = cyberAnimHot
				}
				if x >= 0 && x < cv.w && y >= 0 && y < cv.h {
					cv.c[y*cv.w+x] = acell{r: ' '}
				}
				cv.set(x, y, cyberAnimGlyph(v), anFade(col, alpha*(0.45+0.55*v)))
				continue
			}
			for half := 0; half < 2; half++ {
				if (half == 0 && !top) || (half == 1 && !bot) {
					continue
				}
				sy := Y*2 + half
				col := lerp3(ca, cb, float64(X)/float64(lw))
				col = lerp3(col, white, 0.3*(1-float64(sy)/float64(sub)))
				if s >= 2 && sy%2 == 1 { // hologram scan lines
					col = lerp3(animBG, col, 0.78)
				}
				col = lerp3(col, white, 0.85*math.Max(0, 1-math.Abs(float64(X)-sweep)/float64(3+2*s)))
				// just resolved: a flash
				col = lerp3(col, cyberAnimAcid, 0.7*clamp01(1-(t-th0)/0.03))
				cv.px(x, (y0+Y)*2+half, anFade(col, alpha))
			}
		}
	}
}

// cyberAnimText writes s at (x0, y) with a gradient. res = share of the letters already
// decrypted (left to right); the next few are scrambled, the rest hidden.
// ghost > 0 adds a chromatic split that many cells wide (in empty cells only).
func cyberAnimText(cv *acanvas, s string, x0, y int, a, b [3]float64, alpha, res float64, fr int64, ghost int) {
	if alpha <= 0.02 || y < 0 || y >= cv.h {
		return
	}
	rs := []rune(s)
	n := len(rs)
	done := int(res * float64(n+4))
	if ghost > 0 {
		for i, r := range rs {
			if r == ' ' || i >= done-4 {
				continue
			}
			for _, g := range []struct {
				dx  int
				col [3]float64
			}{{-ghost, cyberAnimHot}, {ghost, th.B}} {
				x := x0 + i + g.dx
				if x >= 0 && x < cv.w && cv.c[y*cv.w+x].r == ' ' && (i+g.dx < 0 || i+g.dx >= n || rs[i+g.dx] == ' ') {
					cv.set(x, y, r, anFade(g.col, alpha*0.6))
				}
			}
		}
	}
	for i, r := range rs {
		if i >= done {
			break
		}
		k := 0.0
		if n > 1 {
			k = float64(i) / float64(n-1)
		}
		col := lerp3(a, b, k)
		if r == ' ' {
			continue
		}
		if i >= done-4 && res < 1 { // not decrypted yet
			v := cyberAnimHash(fr, int64(i), int64(y)+60)
			cv.set(x0+i, y, cyberAnimGlyph(v), anFade(lerp3(th.C, col, 0.5), alpha*0.8))
			continue
		}
		cv.set(x0+i, y, r, anFade(col, alpha))
	}
}

// cyberAnimFit: s cut to w cells (plain text)
func cyberAnimFit(s string, w int) string {
	if runewidth.StringWidth(s) <= w {
		return s
	}
	return runewidth.Truncate(s, max(0, w), "")
}

// cyberAnimPlain: a translated line made safe for the scene (single-width glyphs only)
func cyberAnimPlain(s string) string {
	if legacyConsole {
		s = strings.ReplaceAll(s, "♪", "♫")
	}
	var sb strings.Builder
	for _, r := range s {
		if runewidth.RuneWidth(r) == 1 {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// cyberAnimBrackets: four corner brackets around a box, no closed frame
func cyberAnimBrackets(cv *acanvas, x0, y0, x1, y1, arm int, col [3]float64, alpha float64) {
	if alpha <= 0.02 || x0 < 0 || y0 < 0 || x1 >= cv.w || y1 >= cv.h || x1-x0 < 2*arm+4 || y1-y0 < 2 {
		return
	}
	g := []rune("┏┓┗┛━┃")
	if legacyConsole {
		g = []rune("┌┐└┘─│")
	}
	c := anFade(col, alpha)
	cv.set(x0, y0, g[0], c)
	cv.set(x1, y0, g[1], c)
	cv.set(x0, y1, g[2], c)
	cv.set(x1, y1, g[3], c)
	for i := 1; i <= arm; i++ {
		cv.set(x0+i, y0, g[4], c)
		cv.set(x1-i, y0, g[4], c)
		cv.set(x0+i, y1, g[4], c)
		cv.set(x1-i, y1, g[4], c)
	}
	if y1-y0 >= 4 {
		cv.set(x0, y0+1, g[5], c)
		cv.set(x1, y0+1, g[5], c)
		cv.set(x0, y1-1, g[5], c)
		cv.set(x1, y1-1, g[5], c)
	}
}

// ---------- the frame ----------

func animCyber(m *model, ui string, W int) string {
	a := m.anim
	H := m.h
	uiLines := strings.Split(ui, "\n")
	for len(uiLines) < H {
		uiLines = append(uiLines, "")
	}
	if a == nil || H <= 0 {
		return ui
	}
	uiLines = uiLines[:H]
	t := a.progress()
	// the two ends are the interface itself, untouched
	if (!a.closing && t >= cyberAnimIntroEnd) || (a.closing && t <= 0) {
		return strings.Join(uiLines, "\n")
	}
	cw := max(10, W-1) // one spare column: never touch the last one
	el := t * a.dur.Seconds()
	fr := int64(el * 15)
	cv := newACanvas(cw, H)
	slices := cyberAnimSlices(a.seed, H)
	out := make([]string, H)
	mid := float64(H-1) / 2

	if !a.closing {
		cyberAnimIntroScene(cv, a.seed, fr, t, el)
		scene := cv.lines()
		for i, sl := range slices {
			// the middle of the screen (the logo) is replaced last
			d := 1 - math.Abs((float64(sl.y0+sl.y1-1)/2-mid)/math.Max(1, mid))
			st := 0.66 + 0.22*(0.55*sl.r+0.45*d)
			k := (t - st) / cyberAnimSliceIn
			for y := sl.y0; y < sl.y1; y++ {
				switch {
				case k <= 0:
					out[y] = scene[y]
				case k >= 1:
					out[y] = uiLines[y]
				default:
					q := (1 - k) * (1 - k)
					off := sl.dir*int(q*(float64(cw)/5+2)+0.5) + int((cyberAnimHash(a.seed+fr, int64(i), 51)-0.5)*7*(1-k))
					tint, amt := th.A, 0.55*(1-k)
					switch v := cyberAnimHash(a.seed+fr, int64(i), 52); {
					case v < 0.22:
						tint, amt = cyberAnimHot, 0.8*(1-k)
					case v < 0.36:
						tint, amt = cyberAnimAcid, 0.7*(1-k)
					}
					line := cyberAnimTint(uiLines[y], tint, amt, 0.35+0.65*k)
					out[y] = cyberAnimShift(cyberAnimSceneRow(cv, y), line, off, 0.16*(1-k), fr, int64(y))
				}
			}
		}
		return strings.Join(out, "\n")
	}

	cyberAnimOutroScene(cv, a.seed, fr, t)
	scene := cv.lines()
	for i, sl := range slices {
		st := 0.005 + 0.2*sl.r
		k := (t - st) / cyberAnimSliceOut
		for y := sl.y0; y < sl.y1; y++ {
			switch {
			case k <= 0:
				out[y] = uiLines[y]
			case k >= 1 || t >= cyberAnimCut:
				out[y] = scene[y]
			default:
				off := sl.dir*int(k*k*float64(cw)*1.05+0.5) + int((cyberAnimHash(a.seed+fr, int64(i), 53)-0.5)*5*math.Min(1, k*6))
				tint, amt := cyberAnimHot, 0.0
				switch v := cyberAnimHash(a.seed+fr, int64(i), 54); {
				case v < 0.25:
					amt = 0.35 + 0.5*k
				case v < 0.4:
					tint, amt = th.B, 0.35+0.5*k
				}
				line := cyberAnimTint(uiLines[y], tint, amt, 1-0.75*smooth(0.1, 1, k))
				out[y] = cyberAnimShift(cyberAnimSceneRow(cv, y), line, off, 0.03+0.22*k, fr, int64(y))
			}
		}
	}
	return strings.Join(out, "\n")
}

// cyberAnimIntroScene: rain, glitch blocks, the logo and the readout under it
func cyberAnimIntroScene(cv *acanvas, seed, fr int64, t, el float64) {
	cw, H := cv.w, cv.h
	gone := 1 - smooth(0.72, 0.93, t) // the scene leaves while the interface comes

	// the logo, as large as the window takes
	s := max(1, min(4, min((cw-8)/logoW, (H-6)/9)))
	logoOK := cw >= logoW+4 && H >= 9
	lw, lh := logoW*s, 3*s
	if !logoOK {
		lw, lh = min(cw-2, 19), 1
	}
	status := "[OK] LINK ESTABLISHED"
	greet := "// " + spaced(cyberAnimPlain(greeting()), cw-8)
	sub := cyberAnimPlain(T("an.sub"))
	rows := []int{} // rows of the three text lines, -1 = dropped
	gap := 1
	if s >= 2 {
		gap = 2
	}
	blockH := lh + gap + 3
	if blockH > H-2 {
		gap = 0
		blockH = lh + 3
	}
	if blockH > H {
		blockH = min(H, lh+2) // tiny window: drop the sub line
	}
	top := max(0, (H-blockH)/2)
	for i := 0; i < 3; i++ {
		y := top + lh + gap + i
		if y >= H {
			y = -1
		}
		rows = append(rows, y)
	}
	bw := lw
	for _, l := range []string{status, greet, sub} {
		bw = max(bw, runewidth.StringWidth(l))
	}
	bw = min(bw, cw-2)
	bx0, bx1 := (cw-bw)/2-3, (cw-bw)/2+bw+3
	by0, by1 := top-1, top+blockH+1

	cyberAnimRain(cv, seed, el, fr, smooth(0, 0.1, t)*(1-0.45*smooth(0.3, 0.5, t))*gone, bx0, by0, bx1, by1, 1-0.92*smooth(0.1, 0.34, t))
	cyberAnimBlocks(cv, seed, fr, smooth(0.03, 0.14, t)*(1-smooth(0.5, 0.74, t)), bx0, by0, bx1, by1, t > 0.36)

	// logo: decrypts 0.08 … 0.36, the split closes after it and twitches now and then
	lx := (cw - lw) / 2
	d := min(1, s-1) // the small logo is too fine for a standing split
	switch {
	case t < 0.36:
		d = max(1, s-1)
	case cyberAnimHash(seed, fr/2, 61) < 0.16:
		d = min(2, s)
	}
	if logoOK {
		cyberAnimBig(cv, cyberAnimLogoBits(), seed, fr, lx, top, s, t, 0.08, 0.36, gone, d, t < 0.7, th.A, th.B, cyberAnimHot, th.B)
	} else {
		cyberAnimText(cv, cyberAnimFit("B L A N K C L O U D", cw-2), lx, top, th.A, th.B, gone, smooth(0.08, 0.36, t), fr, 0)
	}

	// readout: decryption progress, then LINK ESTABLISHED in acid yellow
	dimc := mustHex(th.Dim)
	if y := rows[0]; y >= 0 && t > 0.06 {
		if t < 0.37 {
			p := clamp01((t - 0.06) / 0.3)
			seg := 12
			bar := strings.Repeat("■", int(p*float64(seg)+0.5)) + strings.Repeat("·", seg-int(p*float64(seg)+0.5))
			l := cyberAnimFit(fmt.Sprintf("[SYS] DECRYPT %s %3d%%", bar, int(p*100)), cw-2)
			cyberAnimText(cv, l, (cw-runewidth.StringWidth(l))/2, y, th.C, th.A, smooth(0.06, 0.12, t), 1, fr, 0)
		} else {
			l := cyberAnimFit(status, cw-2)
			x := (cw - runewidth.StringWidth(l)) / 2
			flash := clamp01(1 - (t-0.37)/0.06)
			col := lerp3(cyberAnimAcid, white, 0.8*flash)
			g := 0
			if cyberAnimHash(seed, fr/2, 63) < 0.12 {
				g = 1
			}
			cyberAnimText(cv, l, x, y, col, col, gone, smooth(0.37, 0.43, t), fr, g)
			if fr%8 < 5 && x-2 >= 0 { // a blinking marker
				cv.set(x-2, y, '■', anFade(cyberAnimHot, gone))
			}
		}
	}
	if y := rows[1]; y >= 0 {
		l := cyberAnimFit(greet, cw-2)
		cyberAnimText(cv, l, (cw-runewidth.StringWidth(l))/2, y, mustHex(th.Text), th.A, gone, smooth(0.38, 0.5, t), fr, 0)
	}
	if y := rows[2]; y >= 0 {
		l := cyberAnimFit(sub, cw-2)
		cyberAnimText(cv, l, (cw-runewidth.StringWidth(l))/2, y, dimc, th.C, gone*smooth(0.44, 0.5, t), smooth(0.44, 0.56, t), fr, 0)
	}

	// corner brackets and tags around the block
	ba := smooth(0.14, 0.24, t) * gone
	cyberAnimBrackets(cv, bx0, by0, bx1-1, by1-1, 2+s, lerp3(th.C, th.A, 0.5), ba)
	if by0 >= 0 && by1-1 < H && bx0 >= 0 && bx1 <= cw && bw >= 40 && ba > 0.02 {
		tag := " [SYS] JACK-IN "
		for i, r := range tag {
			cv.set(bx0+4+s+i, by0, r, anFade(dimc, ba))
		}
		addr := fmt.Sprintf(" 0x%04X ", int(cyberAnimHash(seed, fr/2, 64)*65535))
		for i, r := range addr {
			cv.set(bx1-5-s-len(addr)+i, by1-1, r, anFade(dimc, ba))
		}
	}
}

// cyberAnimOutroScene: static, tear bars and CONNECTION TERMINATED with the goodbye
func cyberAnimOutroScene(cv *acanvas, seed, fr int64, t float64) {
	cw, H := cv.w, cv.h
	if t >= cyberAnimCut { // cut to black: only a dying cursor is left
		if t < 0.95 && fr%4 < 3 {
			cv.set(cw/2, H/2, '_', anFade(cyberAnimHot, 0.7*(1-smooth(cyberAnimCut, 0.95, t))))
		}
		return
	}
	cyberAnimStatic(cv, seed, fr, 0.16*smooth(0.03, 0.3, t)*(1-0.75*smooth(0.5, 0.8, t)))
	cyberAnimBlocks(cv, seed, fr, 0.7*smooth(0.05, 0.25, t)*(1-smooth(0.45, 0.7, t)), 0, 0, 0, 0, false)

	title := "CONNECTION TERMINATED"
	bits := cyberAnimWordBits(title)
	bs := 0 // scale of the big title, 0 = plain text
	if cw >= len(bits[0])+8 && H >= 14 {
		bs = max(1, min(2, min((cw-10)/len(bits[0]), (H-8)/12)))
	}
	if cw >= 50 {
		title = spaced(title, cw-6)
	}
	bye := "// " + spaced(cyberAnimPlain(T("an.bye")), cw-8)
	sub := cyberAnimPlain(T("an.byeSub"))
	tag := "[ERR] SIGNAL LOST"
	type row struct {
		s       string
		a, b    [3]float64
		in, out float64
		big     bool
	}
	dimc := mustHex(th.Dim)
	var rows []row
	if H >= 12 {
		rows = append(rows, row{tag, cyberAnimAcid, cyberAnimAcid, 0.22, 0.3, false}, row{})
	}
	hot := lerp3(cyberAnimHot, white, 0.12)
	rows = append(rows, row{title, hot, lerp3(cyberAnimHot, white, 0.3), 0.27, 0.42, true})
	titleW := runewidth.StringWidth(title)
	if bs > 0 { // the big title takes several rows
		for i := 1; i < (5*bs+1)/2; i++ {
			rows = append(rows, row{})
		}
		titleW = len(bits[0]) * bs
	}
	if H >= 9 {
		rows = append(rows, row{})
	}
	rows = append(rows, row{bye, mustHex(th.Text), th.A, 0.36, 0.5, false})
	if H >= 7 {
		rows = append(rows, row{sub, dimc, th.C, 0.44, 0.58, false})
	}
	top := max(0, (H-len(rows))/2)
	bw := titleW
	for _, r := range rows {
		if !r.big {
			bw = max(bw, runewidth.StringWidth(r.s))
		}
	}
	bw = min(bw, cw-2)
	bx0, bx1 := max(0, (cw-bw)/2-3), min(cw, (cw-bw)/2+bw+3)
	al := smooth(0.22, 0.3, t)
	if al > 0.02 {
		// a quiet band behind the words, edged with broken signal lines
		y0, y1 := top-1, top+len(rows)
		if t > 0.26 {
			cv.calm(bx0, y0, bx1-bx0, y1-y0+1)
		}
		for _, y := range []int{y0, y1} {
			if y < 0 || y >= H {
				continue
			}
			for x := 0; x < cw; x++ {
				v := cyberAnimHash(seed+fr/2, int64(x/3), int64(y))
				if v < 0.25 {
					continue
				}
				col := th.C
				if x >= bx0 && x < bx1 {
					col = cyberAnimHot
				}
				cv.set(x, y, '─', anFade(col, al*(0.35+0.5*v)))
			}
		}
	}
	// the last moments: the words shake apart
	shake := smooth(0.78, cyberAnimCut, t)
	for i, r := range rows {
		if r.s == "" || t < r.in {
			continue
		}
		y := top + i
		l := cyberAnimFit(r.s, cw-2)
		x := (cw - runewidth.StringWidth(l)) / 2
		res := smooth(r.in, r.out, t)
		g := 0
		if r.big && (cyberAnimHash(seed, fr/2, 71) < 0.1 || shake > 0) {
			g = 1
		}
		jump := 0
		if shake > 0 {
			jump = int((cyberAnimHash(seed+fr, int64(i), 72) - 0.5) * 14 * shake)
			x += jump
			res = 1 - 0.5*shake*cyberAnimHash(seed+fr, int64(i), 73)
		}
		flick := 1.0
		if cyberAnimHash(seed+fr, int64(i), 74) < 0.1 {
			flick = 0.7
		}
		if r.big && bs > 0 {
			d := bs - 1
			if g > 0 {
				d = bs
			}
			cyberAnimBig(cv, bits, seed, fr, (cw-titleW)/2+jump, y, bs, t, r.in, r.out, flick, d, true, r.a, r.b, th.A, th.B)
			continue
		}
		cyberAnimText(cv, l, x, y, r.a, r.b, flick, res, fr, g)
	}
}
