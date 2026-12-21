package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Style "retro" — tape deck & CRT. A late-80s home computer: two file-manager
// panes with DOS double-line frames on top (playlists | tracks), a full-width
// cassette deck along the bottom (reels turning with m.angle, the tape moving
// from the left reel to the right one with the track, the cover as the label
// sticker, a tape counter, LED meters, chunky transport keys), a command line
// and a function-key bar. The whole screen is drawn into a cell canvas, so the
// CRT effects (scanlines, a drifting phosphor glow line) apply to everything.

// the two signature colors of the style: LED amber and LED red
var (
	retroAmber = [3]float64{255, 176, 48}
	retroRed   = [3]float64{255, 72, 56}
)

type retroPal struct {
	bg, text, dim, deep, play [3]float64
	frame, frameOff, bar      [3]float64
}

func retroPalette() *retroPal {
	bg := [3]float64{11, 14, 20}
	return &retroPal{bg: bg, text: mustHex(th.Text), dim: mustHex(th.Dim), deep: mustHex(th.Deep), play: mustHex(th.Play),
		frame: th.A, frameOff: lerp3(bg, th.C, 0.62), bar: lerp3(bg, th.C, 0.3)}
}

// retroG picks a glyph: the nice one, or the one every console font has
func retroG(nice, compat string) string {
	if legacyConsole {
		return compat
	}
	return nice
}

// ---------------- the cell canvas ----------------

type retroCell struct {
	r      rune // 0 = the second half of a wide rune
	fg, bg [3]float64
	hasBg  bool
	bold   bool
}

type retroCanvas struct {
	w, h int
	c    []retroCell
}

func retroNewCanvas(w, h int) *retroCanvas {
	cv := &retroCanvas{w: w, h: h, c: make([]retroCell, w*h)}
	for i := range cv.c {
		cv.c[i].r = ' '
	}
	return cv
}

// put replaces a cell, keeping wide runes whole
func (cv *retroCanvas) put(x, y int, c retroCell) {
	if x < 0 || y < 0 || x >= cv.w || y >= cv.h {
		return
	}
	i := y*cv.w + x
	if cv.c[i].r == 0 && x > 0 {
		cv.c[i-1].r = ' '
	}
	if x+1 < cv.w && cv.c[i+1].r == 0 {
		cv.c[i+1].r = ' '
	}
	cv.c[i] = c
}

// set draws one glyph, keeping the background of the cell
func (cv *retroCanvas) set(x, y int, r rune, fg [3]float64, bold bool) {
	if x < 0 || y < 0 || x >= cv.w || y >= cv.h {
		return
	}
	c := cv.c[y*cv.w+x]
	c.r, c.fg, c.bold = r, fg, bold
	cv.put(x, y, c)
}

func (cv *retroCanvas) write(x, y int, s string, fg, bg [3]float64, useBg, bold bool) int {
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x >= 0 && y >= 0 && y < cv.h && x+rw <= cv.w {
			c := cv.c[y*cv.w+x]
			c.r, c.fg, c.bold = r, fg, bold
			if useBg {
				c.bg, c.hasBg = bg, true
			}
			cv.put(x, y, c)
			if rw == 2 {
				c.r = ' '
				cv.put(x+1, y, c)
				cv.c[y*cv.w+x+1].r = 0
			}
		}
		x += rw
	}
	return x
}

// text writes plain text over whatever background is there; returns the next column
func (cv *retroCanvas) text(x, y int, s string, fg [3]float64, bold bool) int {
	return cv.write(x, y, s, fg, fg, false, bold)
}

// textOn writes plain text on its own background
func (cv *retroCanvas) textOn(x, y int, s string, fg, bg [3]float64, bold bool) int {
	return cv.write(x, y, s, fg, bg, true, bold)
}

func (cv *retroCanvas) hline(x, y, w int, r rune, fg [3]float64) {
	for i := 0; i < w; i++ {
		cv.set(x+i, y, r, fg, false)
	}
}

// fill paints a rectangle of empty cells with a background
func (cv *retroCanvas) fill(x, y, w, h int, bg [3]float64) {
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			cv.put(x+i, y+j, retroCell{r: ' ', fg: bg, bg: bg, hasBg: true})
		}
	}
}

func (cv *retroCanvas) clear(x, y, w, h int) {
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			cv.put(x+i, y+j, retroCell{r: ' '})
		}
	}
}

// rowBg gives a background to the cells of a row that have none
func (cv *retroCanvas) rowBg(y int, bg [3]float64) {
	if y < 0 || y >= cv.h {
		return
	}
	for x := 0; x < cv.w; x++ {
		if c := &cv.c[y*cv.w+x]; !c.hasBg {
			c.bg, c.hasBg = bg, true
		}
	}
}

// dim fades everything drawn so far toward the background
func (cv *retroCanvas) dim(p *retroPal, k float64) {
	for i := range cv.c {
		c := &cv.c[i]
		c.fg, c.bold = lerp3(p.bg, c.fg, k), false
		if c.hasBg {
			c.bg = lerp3(p.bg, c.bg, k)
		}
	}
}

var retroBasic = [16][3]float64{{0, 0, 0}, {205, 49, 49}, {13, 188, 121}, {229, 229, 16}, {36, 114, 200}, {188, 63, 188}, {17, 168, 205}, {229, 229, 229},
	{102, 102, 102}, {241, 76, 76}, {35, 209, 139}, {245, 245, 67}, {59, 142, 234}, {214, 112, 214}, {41, 184, 219}, {255, 255, 255}}

// retroXterm: a color of the 256-color palette
func retroXterm(n int) [3]float64 {
	switch {
	case n < 0:
		return retroBasic[0]
	case n < 16:
		return retroBasic[n]
	case n < 232:
		n -= 16
		lv := func(v int) float64 {
			if v == 0 {
				return 0
			}
			return float64(55 + v*40)
		}
		return [3]float64{lv(n / 36), lv(n / 6 % 6), lv(n % 6)}
	}
	g := float64(8 + (min(n, 255)-232)*10)
	return [3]float64{g, g, g}
}

// ansi draws a ready line with ANSI colors (the panels' content, the footer)
// into at most w cells starting at x, y
func (cv *retroCanvas) ansi(x, y, w int, s string, p *retroPal) {
	fg, bg := p.text, p.bg
	hasBg, bold, rev := false, false, false
	cx := x
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				ps := strings.Split(s[i+2:j], ";")
				for k := 0; k < len(ps); k++ {
					n, _ := strconv.Atoi(ps[k])
					switch {
					case n == 0:
						fg, bg, hasBg, bold, rev = p.text, p.bg, false, false, false
					case n == 1:
						bold = true
					case n == 22:
						bold = false
					case n == 7:
						rev = true
					case n == 27:
						rev = false
					case n == 39:
						fg = p.text
					case n == 49:
						hasBg = false
					case n >= 30 && n <= 37:
						fg = retroBasic[n-30]
					case n >= 90 && n <= 97:
						fg = retroBasic[n-90+8]
					case n >= 40 && n <= 47:
						bg, hasBg = retroBasic[n-40], true
					case n >= 100 && n <= 107:
						bg, hasBg = retroBasic[n-100+8], true
					case (n == 38 || n == 48) && k+1 < len(ps):
						var col [3]float64
						ok := false
						if ps[k+1] == "2" && k+4 < len(ps) {
							for q := 0; q < 3; q++ {
								v, _ := strconv.Atoi(ps[k+2+q])
								col[q] = float64(v)
							}
							k, ok = k+4, true
						} else if ps[k+1] == "5" && k+2 < len(ps) {
							v, _ := strconv.Atoi(ps[k+2])
							col, k, ok = retroXterm(v), k+2, true
						}
						if ok && n == 38 {
							fg = col
						} else if ok {
							bg, hasBg = col, true
						}
					}
				}
			}
			i = j + 1
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == '\n' {
			break
		}
		rw := runewidth.RuneWidth(r)
		if rw == 0 || r < 32 {
			continue
		}
		c := retroCell{r: r, fg: fg, bg: bg, hasBg: hasBg, bold: bold}
		if rev {
			c.fg, c.bg, c.hasBg = bg, fg, true
		}
		if cx+rw > x+w {
			if cx < x+w {
				c.r = ' '
				cv.put(cx, y, c)
			}
			break
		}
		cv.put(cx, y, c)
		if rw == 2 && cx+1 < cv.w && y >= 0 && y < cv.h && cx >= 0 {
			c.r = ' '
			cv.put(cx+1, y, c)
			cv.c[y*cv.w+cx+1].r = 0
		}
		cx += rw
	}
}

// frame: a DOS double-line box
func (cv *retroCanvas) frame(x, y, w, h int, col [3]float64) {
	if w < 2 || h < 2 {
		return
	}
	cv.hline(x+1, y, w-2, '═', col)
	cv.hline(x+1, y+h-1, w-2, '═', col)
	for j := 1; j < h-1; j++ {
		cv.set(x, y+j, '║', col, false)
		cv.set(x+w-1, y+j, '║', col, false)
	}
	cv.set(x, y, '╔', col, false)
	cv.set(x+w-1, y, '╗', col, false)
	cv.set(x, y+h-1, '╚', col, false)
	cv.set(x+w-1, y+h-1, '╝', col, false)
}

// caption: an inverse-video title in the middle of a frame's top border
func (cv *retroCanvas) caption(x, y, w int, title string, fg, bg [3]float64) {
	s := " " + trunc(title, w-8) + " "
	if w < 10 || strings.TrimSpace(s) == "" {
		return
	}
	cv.textOn(x+(w-runewidth.StringWidth(s))/2, y, s, fg, bg, true)
}

func retroInts(c [3]float64, k float64) [3]int {
	return [3]int{int(clamp(c[0] * k)), int(clamp(c[1] * k)), int(clamp(c[2] * k))}
}

// render turns the canvas into the frame and adds the CRT: every other row a
// little dimmer (scanlines) and a soft glow line drifting down the screen
func (cv *retroCanvas) render(p *retroPal) string {
	var sb strings.Builder
	sb.Grow(cv.w * cv.h * 14)
	glow := -100.0
	if !lowPerfOn {
		glow = math.Mod(float64(time.Now().UnixMilli())/140, float64(cv.h+18)) - 9
	}
	for y := 0; y < cv.h; y++ {
		k := 1.0
		if y%2 == 1 {
			k = 0.84
		}
		g := math.Max(0, 1-math.Abs(float64(y)-glow)/3.2)
		colored := false
		var lf, lb [3]int
		lhb, lbold := false, false
		for x := 0; x < cv.w; x++ {
			c := &cv.c[y*cv.w+x]
			if c.r == 0 {
				continue
			}
			hb := c.hasBg || g > 0
			if c.r == ' ' && !hb {
				if colored {
					sb.WriteString("\x1b[0m")
					colored = false
				}
				sb.WriteByte(' ')
				continue
			}
			f := retroInts(c.fg, k*(1+0.25*g))
			var b [3]int
			if c.hasBg {
				b = retroInts(c.bg, k*(1+0.12*g))
			} else if hb {
				b = retroInts(lerp3(p.bg, th.A, 0.07*g), 1)
			}
			if !colored || f != lf || b != lb || hb != lhb || c.bold != lbold {
				sb.WriteString("\x1b[0")
				if c.bold {
					sb.WriteString(";1")
				}
				sb.WriteString(";38;2;" + strconv.Itoa(f[0]) + ";" + strconv.Itoa(f[1]) + ";" + strconv.Itoa(f[2]))
				if hb {
					sb.WriteString(";48;2;" + strconv.Itoa(b[0]) + ";" + strconv.Itoa(b[1]) + ";" + strconv.Itoa(b[2]))
				}
				sb.WriteByte('m')
				colored, lf, lb, lhb, lbold = true, f, b, hb, c.bold
			}
			sb.WriteRune(c.r)
		}
		if colored {
			sb.WriteString("\x1b[0m")
		}
		if y < cv.h-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// ---------------- half-block pixels ----------------

type retroPix struct {
	w, h int
	px   [][3]float64
	on   []bool
}

func retroNewPix(w, h int) *retroPix {
	return &retroPix{w: w, h: h, px: make([][3]float64, w*h), on: make([]bool, w*h)}
}

func (pb *retroPix) set(x, y int, c [3]float64) {
	if x < 0 || y < 0 || x >= pb.w || y >= pb.h {
		return
	}
	pb.px[y*pb.w+x], pb.on[y*pb.w+x] = c, true
}

// blit draws the pixels as half-blocks, the first one at cell x, y
func (pb *retroPix) blit(cv *retroCanvas, x, y int) {
	for row := 0; row < pb.h/2; row++ {
		for col := 0; col < pb.w; col++ {
			i1, i2 := row*2*pb.w+col, (row*2+1)*pb.w+col
			switch {
			case pb.on[i1] && pb.on[i2]:
				cv.put(x+col, y+row, retroCell{r: '▀', fg: pb.px[i1], bg: pb.px[i2], hasBg: true})
			case pb.on[i1]:
				cv.put(x+col, y+row, retroCell{r: '▀', fg: pb.px[i1]})
			case pb.on[i2]:
				cv.put(x+col, y+row, retroCell{r: '▄', fg: pb.px[i2]})
			}
		}
	}
}

// retroTex: the cover's color in pixel i, j of a w × h picture (area average)
func retroTex(c *Cover, i, j, w, h int) [3]float64 {
	n := c.n
	x0, x1 := i*n/w, (i+1)*n/w
	y0, y1 := j*n/h, (j+1)*n/h
	x1, y1 = min(n, max(x1, x0+1)), min(n, max(y1, y0+1))
	var r, g, b, cnt float64
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px := c.px[y*n+x]
			r, g, b, cnt = r+float64(px[0]), g+float64(px[1]), b+float64(px[2]), cnt+1
		}
	}
	if cnt == 0 {
		return [3]float64{}
	}
	return [3]float64{r / cnt, g / cnt, b / cnt}
}

// ---------------- the cassette ----------------

// retroCass: the measures of a cassette ch rows high. From the left: the shell,
// the cover as a square sticker, then the label with the window and the reels.
type retroCass struct {
	cw, ch       int
	side, mL     int // shell columns at the sides, label margin left of the cover
	top, bot     int // rows: the thin upper edge of the shell, the shell under the label
	covW, covH   int
	nText        int // rows of handwriting on the label (title, artist)
	stripe       int // a row of color stripes under the window
	winRows      int
	winW, reelR  int // sub-pixels
	winX, coverX int // columns inside the cassette
}

func retroCassLayout(ch int) retroCass {
	c := retroCass{ch: ch, side: 2, mL: 1, bot: 1}
	if ch <= 6 {
		c.side, c.mL = 1, 0
	}
	if ch >= 10 {
		c.top, c.bot = 1, 2
	}
	if ch >= 13 {
		c.bot = 3
	}
	lab := ch - c.top - c.bot
	c.covH, c.covW = lab, lab*2
	switch {
	case lab >= 10:
		c.nText = 2
	case lab >= 6:
		c.nText = 1
	}
	if lab >= 5 {
		c.stripe = 1
	}
	c.winRows = lab - c.nText - c.stripe
	c.reelR = max(1, c.winRows-1)
	c.winW = 2*(2*c.reelR+1) + max(1, c.reelR/2) + 2
	c.coverX = c.side + c.mL
	c.winX = c.coverX + c.covW + 1
	c.cw = c.winX + c.winW + 1 + c.side
	return c
}

// retroCassette draws the cassette at x0, y0: frac is how much of the tape has
// moved to the right reel. Registers the "cover" zone on the sticker.
func retroCassette(m *model, cv *retroCanvas, p *retroPal, c retroCass, x0, y0 int, frac float64) {
	PW, PH := c.cw, c.ch*2
	pb := retroNewPix(PW, PH)
	shell := lerp3(p.bg, th.C, 0.62)
	shellHi := lerp3(shell, p.text, 0.3)
	shellLo := lerp3(p.bg, th.C, 0.44)
	paper := lerp3(p.text, th.A, 0.1)
	ink := [3]float64{16, 18, 26}
	win := [3]float64{5, 6, 10}
	tape := lerp3(p.bg, th.B, 0.46)
	lab := c.ch - c.top - c.bot
	lab0, lab1 := 2*c.top, 2*(c.top+lab) // the label, sub-pixel rows

	for y := c.top; y < PH; y++ {
		for x := 0; x < PW; x++ {
			if (x == 0 || x == PW-1) && (y == c.top || y == PH-1) {
				continue // rounded corners
			}
			col := shell
			switch {
			case y == c.top:
				col = shellHi
			case y >= lab1:
				col = shellLo
			}
			pb.set(x, y, col)
		}
	}
	for y := lab0; y < lab1; y++ {
		for x := c.side; x < PW-c.side; x++ {
			pb.set(x, y, paper)
		}
	}
	// the raised part under the label, with the holes of the tape path
	ty0 := lab1 + min(1, c.bot-1)
	for y := ty0; y < PH; y++ {
		in := max(0, 2-(y-ty0))
		for x := PW*18/100 + in; x < PW*82/100-in; x++ {
			pb.set(x, y, lerp3(shellLo, p.text, 0.16))
		}
	}
	hw, hh := max(1, c.bot), max(1, c.bot-1)
	for _, f := range []int{32, 45, 55, 68} {
		for y := lab1 + c.bot; y < min(PH, lab1+c.bot+hh); y++ {
			for x := PW*f/100 - hw/2; x < PW*f/100-hw/2+hw; x++ {
				pb.set(x, y, win)
			}
		}
	}

	// the cover sticker
	for j := 0; j < c.covH*2; j++ {
		for i := 0; i < c.covW; i++ {
			col := [3]float64{14, 16, 22}
			if m.artMode >= 1 {
				col = retroTex(m.cover, i, j, c.covW, c.covH*2)
			}
			pb.set(c.coverX+i, lab0+j, col)
		}
	}

	// the window with the two reels
	wr0 := c.top + c.nText
	wy0, wy1 := 2*wr0, 2*(wr0+c.winRows)
	for y := wy0; y < wy1; y++ {
		for x := c.winX; x < c.winX+c.winW; x++ {
			pb.set(x, y, win)
		}
	}
	R := float64(c.reelR)
	cxL, cxR := float64(c.winX+1)+R+0.5, float64(c.winX+c.winW-1)-R-0.5
	cy := float64(wy0) + R + 0.5
	ang := m.angle * 3
	hubR := math.Max(1, R*0.38)
	lobes := 2.0
	if hubR >= 3.2 {
		lobes = 3
	}
	reel := func(cx, amount float64) {
		rmin := hubR + 0.6
		rp := rmin + (R+0.5-rmin)*math.Max(0, math.Min(1, amount))
		for y := wy0; y < wy1-1; y++ {
			for x := int(cx - R - 1); x <= int(cx+R+1); x++ {
				dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
				d := math.Hypot(dx, dy)
				switch {
				case d > R+0.5:
				case d <= hubR:
					col := paper
					if c.reelR >= 4 {
						switch {
						case d < hubR*0.4:
							col = win
						case math.Cos(lobes*(math.Atan2(dy, dx)-ang)) < 0:
							col = lerp3(win, paper, 0.3)
						}
					}
					pb.set(x, y, col)
				case d <= rp:
					k := 0.0
					if d > rp-1 {
						k = 0.22 // the edge of the pack catches the light
					}
					pb.set(x, y, lerp3(tape, p.text, k))
				case c.reelR >= 5 && d > R-0.5: // the rim of the clear flange
					pb.set(x, y, lerp3(win, p.text, 0.16))
				}
			}
		}
	}
	reel(cxL, 1-frac)
	reel(cxR, frac)
	// the tape running along the bottom of the window
	shift := int(m.pos * 6)
	for x := int(cxL); x <= int(cxR); x++ {
		col := lerp3(tape, p.text, 0.18)
		if ((x-shift)%4+4)%4 == 0 {
			col = lerp3(tape, p.text, 0.5)
		}
		pb.set(x, wy1-1, col)
	}
	if c.stripe == 1 {
		for x := c.winX; x < c.winX+c.winW; x++ {
			pb.set(x, wy1, th.A)
			pb.set(x, wy1+1, th.B)
		}
	}
	pb.blit(cv, x0, y0)

	// what is written with characters on top of the pixels
	if m.artMode == 0 {
		for j := 0; j < c.covH; j++ {
			for i := 0; i < c.covW; i++ {
				a, b := retroTex(m.cover, i, j*2, c.covW, c.covH*2), retroTex(m.cover, i, j*2+1, c.covW, c.covH*2)
				col := lerp3(a, b, 0.5)
				lum := (0.3*col[0] + 0.59*col[1] + 0.11*col[2]) / 255
				ch := rune(ramp[min(len(ramp)-1, 1+int(lum*float64(len(ramp)-1)))])
				if mx := math.Max(col[0], math.Max(col[1], col[2])); mx > 0 {
					f := math.Min(255/mx, 1.8)
					col = [3]float64{clamp(col[0] * f), clamp(col[1] * f), clamp(col[2] * f)}
				}
				cv.set(x0+c.coverX+i, y0+c.top+j, ch, col, false)
			}
		}
	}
	m.addZone(x0+c.coverX, y0+c.top, c.covW, c.covH, "cover", 0, "")
	if t := m.nowPlaying(); c.nText > 0 {
		title, artist := "SIDE A", "C-90"
		if t != nil {
			title, artist = t.Title, t.Artist
		}
		tx := x0 + c.winX
		if c.winW >= 24 {
			tx = cv.textOn(tx, y0+c.top, " A ", paper, ink, true) + 1
		}
		cv.text(tx, y0+c.top, trunc(title, x0+c.winX+c.winW-tx), ink, true)
		if c.nText > 1 {
			cv.text(x0+c.winX, y0+c.top+1, trunc(artist, c.winW), lerp3(ink, paper, 0.3), false)
		}
	}
	if c.reelR < 4 { // tiny reels: a turning stroke in the hub
		q := int(math.Floor(math.Mod(ang, math.Pi)/(math.Pi/4))) % 4
		g := []string{"|", "/", "-", "\\"}[q]
		for _, cx := range []float64{cxL, cxR} {
			cv.textOn(x0+int(cx), y0+int(cy)/2, g, ink, paper, true)
		}
	}
}

// ---------------- LED meters, keys, bars ----------------

// retroLED: the color of an LED at height f (0…1) of a meter
func retroLED(p *retroPal, f float64) [3]float64 {
	switch {
	case f < 0.6:
		return p.play
	case f < 0.85:
		return retroAmber
	}
	return retroRed
}

// retroSpectrum: an LED matrix — nb columns bw cells wide (one cell apart), rows high
func retroSpectrum(m *model, cv *retroCanvas, p *retroPal, x, y, nb, bw, rows int) {
	for b := 0; b < nb; b++ {
		v := m.eq[b*eqBars/nb]
		lit := int(v*float64(rows) + 0.5)
		for j := 0; j < rows; j++ { // from the bottom
			col := retroLED(p, float64(j)/float64(max(1, rows-1)))
			if j >= lit {
				col = lerp3(p.bg, col, 0.13)
			}
			cv.hline(x+b*(bw+1), y+rows-1-j, bw, '▄', col)
		}
	}
}

// retroMeter: one horizontal LED bar n cells long
func retroMeter(cv *retroCanvas, p *retroPal, x, y, n int, v float64) {
	lit := int(v*float64(n) + 0.5)
	for i := 0; i < n; i++ {
		col := retroLED(p, float64(i)/float64(max(1, n-1)))
		if i >= lit {
			col = lerp3(p.bg, col, 0.15)
		}
		cv.set(x+i, y, '▌', col, false)
	}
}

// retroKeyCap: a chunky key, rows = 1…3 high
func retroKeyCap(cv *retroCanvas, p *retroPal, x, y, w, rows int, label string, on bool) {
	body, fg := lerp3(p.bg, th.C, 0.62), p.text
	if on {
		body, fg = p.play, p.bg
	}
	ly := y
	if rows >= 3 {
		cv.hline(x, y, w, '▄', lerp3(body, p.text, 0.4))
		ly++
	}
	cv.fill(x, ly, w, 1, body)
	cv.textOn(x+(w-runewidth.StringWidth(label))/2, ly, label, fg, body, true)
	if rows >= 2 {
		cv.hline(x, ly+1, w, '▀', lerp3(body, p.bg, 0.62))
	}
}

// retroSeek: the tape-position bar, w cells; registers the "seek" zone
func retroSeek(m *model, cv *retroCanvas, p *retroPal, x, y, w int) {
	frac := 0.0
	if m.dur > 0 {
		frac = math.Max(0, math.Min(1, m.pos/m.dur))
	}
	knob := int(frac*float64(w-1) + 0.5)
	for i := 0; i < w; i++ {
		switch {
		case i < knob:
			cv.set(x+i, y, '▄', lerp3(th.C, th.A, float64(i)/float64(max(1, w-1))), false)
		case i == knob:
			cv.set(x+i, y, '█', th.B, false)
		default:
			cv.set(x+i, y, '▄', p.deep, false)
		}
	}
	m.addZone(x, y, w, 1, "seek", 0, "")
}

// retroVolume: the 10-cell volume wedge (0…200); registers the "vol" zone
func retroVolume(m *model, cv *retroCanvas, p *retroPal, x, y int) {
	wedge := []rune("▁▂▂▃▄▅▅▆▇█")
	vb := (m.vol*10 + 100) / 200
	for i := 0; i < 10; i++ {
		col := lerp3(th.C, th.A, float64(i)/4)
		if i >= 5 { // above 100 %: the amplifier is overdriven
			col = lerp3(retroAmber, retroRed, float64(i-5)/4)
		}
		r := wedge[i]
		if legacyConsole {
			r = '█'
		}
		if i >= vb {
			col = p.deep
			if legacyConsole {
				r = '░'
			}
		}
		cv.set(x+i, y, r, col, false)
	}
	m.addZone(x, y, 10, 1, "vol", 0, "")
}

func (m *model) retroState(p *retroPal) (string, [3]float64) {
	switch {
	case !m.playing:
		return G.Stop + " STOP", p.dim
	case m.buffering:
		if lowPerfOn {
			return G.Busy + " LOAD", th.A
		}
		return spinner() + " LOAD", th.A
	case m.paused:
		return G.Pause + " PAUSE", retroAmber
	}
	return G.Play + " PLAY", p.play
}

func (m *model) retroQueueInfo() string {
	switch {
	case m.wv.on:
		s := fmt.Sprintf("%s WAVE · +%d", G.Wave, len(m.queue)-m.qIdx-1)
		if m.wv.loading && !lowPerfOn {
			s += " " + spinner()
		}
		return s
	case m.qName != "" && len(m.queue) > 0:
		return fmt.Sprintf("%s %s  %d/%d", G.Note, sanitize(m.qName), m.qIdx+1, len(m.queue))
	}
	return ""
}

func (m *model) retroLiked() bool {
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

func (m *model) retroFrac() float64 {
	if m.dur <= 0 || m.nowPlaying() == nil {
		return 0
	}
	return math.Max(0, math.Min(1, m.pos/m.dur))
}

// ---------------- the deck ----------------

// retroPlan: what the rows of the deck's middle column are, for ih rows.
// S state line · T title · A artist · a artist + volume · K counter + tape position ·
// L, R the level meters · 1, 2, 3 the transport keys that many rows high · V volume
func retroPlan(ih int) string {
	switch {
	case ih <= 4:
		return "TaK1"
	case ih == 5:
		return "TaK2"
	case ih == 6:
		return "TAK2V"
	case ih == 7:
		return "TAKLR1V"
	case ih == 8:
		return "TAKLR2V"
	case ih == 9:
		return "TAK LR2V"
	case ih == 10:
		return "TA K LR2V"
	case ih == 11:
		return "TA K LR3V"
	case ih == 12:
		return "STA K LR3V"
	case ih == 13:
		return "STA K LR 3V"
	case ih == 14:
		return "S TA K LR 3V"
	}
	return "S TA K LR 3 V"
}

// retroDeck draws the cassette deck into x, y, w × h (frame included) with all
// the player's click zones
func retroDeck(m *model, cv *retroCanvas, p *retroPal, x, y, w, h int, title string) {
	cv.frame(x, y, w, h, lerp3(p.bg, th.B, 0.8))
	cv.caption(x, y, w, title, p.bg, th.B)
	ix, iy, iw, ih := x+1, y+1, w-2, h-2

	var c retroCass
	for ch := min(ih, 17); ch >= 3; ch-- {
		if c = retroCassLayout(ch); c.cw <= iw/2-1 {
			break
		}
	}
	cx, gap := ix+1, 2
	if c.ch <= 6 {
		cx, gap = ix, 1
	}
	retroCassette(m, cv, p, c, cx, iy+(ih-c.ch)/2, m.retroFrac())

	// columns: the cassette | title, tape position, meters, keys | the spectrum
	fx := cx + c.cw + gap
	rest := ix + iw - fx
	nb := 0
	if avail := rest - 46 - 3; ih >= 7 && avail >= 14 {
		nb = min(16, (avail+1)/3)
	}
	fw := rest - 1
	if c.ch <= 6 {
		fw = rest
	}
	if nb > 0 {
		vw := nb*3 - 1
		fw = rest - vw - 4
		vx := fx + fw + 3
		for j := 0; j < ih; j++ {
			cv.set(vx-2, iy+j, '│', p.deep, false)
		}
		if eqMode(m.cfg) == eqOrb && vw >= 10 && ih >= 4 { // the Pulsar as an LED panel: green, amber, red, in steps
			sk := &orbSkin{a: p.play, b: retroAmber, c: retroRed, bg: p.bg, quant: 4, noSparks: true}
			for j, ln := range m.viewOrbSkin(vw, ih-1, sk) {
				cv.ansi(vx, iy+j, vw, ln, p)
			}
			cv.text(vx+(vw-6)/2, iy+ih-1, "PULSAR", p.dim, false)
		} else if retroSpectrum(m, cv, p, vx, iy, nb, 2, ih-1); vw >= 26 {
			for i, lbl := range []string{"60", "250", "1k", "4k", "16k"} {
				cv.text(vx+i*(vw-len(lbl))/4, iy+ih-1, lbl, p.dim, false)
			}
		} else {
			cv.text(vx+(vw-8)/2, iy+ih-1, "SPECTRUM", p.dim, false)
		}
	}

	t := m.nowPlaying()
	title2, artist := T("silence"), T("hintSearch")
	if t != nil {
		title2, artist = t.Title, t.Artist
	}
	state, stateCol := m.retroState(p)
	info := m.retroQueueInfo()
	plan := retroPlan(ih)
	hasS := strings.Contains(plan, "S")
	total := 0
	for _, r := range plan {
		switch r {
		case '2':
			total += 2
		case '3':
			total += 3
		default:
			total++
		}
	}
	var lv [2]float64
	for i, v := range m.eq {
		lv[i%2] += v / float64(eqBars/2)
	}
	ry := iy + max(0, (ih-total)/2)
	volAt := func(vx, vy int, label bool) {
		if label {
			vx = cv.text(vx, vy, "VOL ", p.dim, false)
		}
		retroVolume(m, cv, p, vx, vy)
		cv.text(vx+10, vy, fmt.Sprintf(" %3d", m.vol), p.text, false)
	}
	for _, r := range plan {
		switch r {
		case 'S':
			sx := cv.text(fx, ry, state, stateCol, true)
			if info != "" && fw-(sx-fx) > 8 {
				sx = cv.text(sx, ry, "  │ ", p.deep, false)
				note := trunc(info, fx+fw-sx)
				cv.text(sx, ry, note, p.dim, false)
				m.addNowLink(sx, ry, note, "playingQueue")
			}
		case 'T':
			tw := fw
			if !hasS {
				sw := runewidth.StringWidth(state)
				cv.text(fx+fw-sw, ry, state, stateCol, true)
				tw = fw - sw - 1
			}
			title := trunc(title2, tw)
			cv.text(fx, ry, title, th.A, true)
			if t != nil {
				m.addNowLink(fx, ry, title, "song")
			}
		case 'A', 'a':
			aw := fw - 3
			if r == 'a' {
				if fw >= 42 {
					volAt(fx+fw-18, ry, true)
					aw -= 19
				} else {
					volAt(fx+fw-14, ry, false)
					aw -= 15
				}
			}
			s := trunc(artist, aw)
			acol := th.B
			if t == nil {
				acol = p.dim
			}
			ax := cv.text(fx, ry, s, acol, false)
			if t != nil {
				source := srcTag(t.Source)
				m.addNowLink(fx, ry, s, "artist")
				cv.ansi(ax+1, ry, 2, source, p)
				m.addNowLink(ax+1, ry, source, "song")
			}
		case 'K':
			// the mechanical tape counter, then the position on the tape
			kx := fx
			for _, d := range fmt.Sprintf("%03d", int(math.Max(0, m.pos))%1000) {
				kx = cv.textOn(kx, ry, string(d), p.text, p.deep, true)
			}
			tpos, tdur := fmtDur(m.pos), fmtDur(m.dur)
			kx = cv.text(kx+1, ry, tpos, p.text, false)
			pw := max(5, fx+fw-kx-2-runewidth.StringWidth(tdur))
			retroSeek(m, cv, p, kx+1, ry, pw)
			cv.text(kx+pw+2, ry, tdur, p.dim, false)
		case 'L', 'R':
			i := 0
			if r == 'R' {
				i = 1
			}
			cv.text(fx, ry, string(r), p.dim, true)
			n := min(72, fw-2)
			retroMeter(cv, p, fx+2, ry, n, math.Min(1, lv[i]*1.2))
		case '1', '2', '3':
			m.retroKeys(cv, p, fx, ry, fw, int(r-'0'))
			ry += int(r-'0') - 1
		case 'V':
			volAt(fx, ry, true)
			if !hasS && info != "" && fw > 30 {
				s := trunc(info, fw-20)
				x := fx + fw - runewidth.StringWidth(s)
				cv.text(x, ry, s, p.dim, false)
				m.addNowLink(x, ry, s, "playingQueue")
			}
		}
		ry++
	}
}

// retroKeys: the row of transport keys, rows high, fitted into w cells
func (m *model) retroKeys(cv *retroCanvas, p *retroPal, x, y, w, rows int) {
	pp := G.Play
	if m.playing && !m.paused {
		pp = G.Pause
	}
	type key struct {
		long, short, act string
		on               bool
	}
	rep := [4]string{G.Rep + " OFF", G.Rep + " ALL", G.Rep + " ONE", G.Wave + " SIM"}[m.repeat%4]
	repS := [4]string{G.Rep + "-", G.Rep + "A", G.Rep + "1", G.Wave + "S"}[m.repeat%4]
	keys := []key{{G.Prev, G.Prev, "prev", false}, {pp, pp, "play", m.playing && !m.paused}, {G.Next, G.Next, "next", false},
		{"♥", "♥", "like", m.retroLiked()}, {G.Wave + " WAVE", G.Wave, "wave", m.wv.on}, {G.Shuf + " SHUF", G.Shuf, "shuffle", m.shuffle},
		{rep, repS, "repeat", m.repeat > 0}}
	width := func(short bool, padW, gap int) int {
		n := 0
		for _, k := range keys {
			s := k.long
			if short {
				s = k.short
			}
			n += runewidth.StringWidth(s) + 2*padW + gap
		}
		return n - gap
	}
	short, padW, gap := false, 1, 1
	switch {
	case width(false, 2, 2) <= w:
		padW, gap = 2, 2
	case width(false, 1, 1) <= w:
	case width(true, 1, 1) <= w:
		short = true
	default:
		short, gap = true, 0
	}
	kx := x
	for _, k := range keys {
		s := k.long
		if short {
			s = k.short
		}
		kw := runewidth.StringWidth(s) + 2*padW
		if kx+kw > x+w {
			break
		}
		retroKeyCap(cv, p, kx, y, kw, rows, s, k.on)
		m.addZone(kx, y, kw, rows, "btn", 0, k.act)
		kx += kw + gap
	}
}

// retroStrip: the deck squeezed into one row (small windows, the settings):
// play / pause, the title and the tape position
func retroStrip(m *model, cv *retroCanvas, p *retroPal, y int) {
	W := cv.w
	cv.fill(0, y, W, 1, p.bar)
	state, stateCol := m.retroState(p)
	x := cv.text(1, y, state, stateCol, true)
	m.addZone(0, y, x+1, 1, "btn", 0, "play")
	name := T("silence")
	if t := m.nowPlaying(); t != nil {
		name = t.Title
		if t.Artist != "" {
			name += " · " + t.Artist
		}
	}
	tpos, tdur := fmtDur(m.pos), fmtDur(m.dur)
	pw := max(8, W/4)
	rx := W - 1 - runewidth.StringWidth(tdur) - 1 - pw - 1 - runewidth.StringWidth(tpos)
	cv.text(x+2, y, trunc(name, rx-x-4), p.text, false)
	rx = cv.text(rx, y, tpos, p.text, false)
	retroSeek(m, cv, p, rx+1, y, pw)
	cv.text(rx+pw+2, y, tdur, p.dim, false)
}

func retroDeckH(H int, compact bool) int {
	d := max(6, min(19, ((H-3)*3+9)/8))
	if compact && H < 40 {
		d = 6
	}
	return d
}

// ---------------- the screens ----------------

func viewRetro(m *model, W, H int) string {
	p := retroPalette()
	cv := retroNewCanvas(W, H)
	switch {
	case m.settings:
		retroSettings(m, cv, p)
	case m.karaoke:
		retroKaraoke(m, cv, p)
	default:
		retroMain(m, cv, p)
	}
	if m.help { // a dialog window over the dimmed screen; any key or click closes it
		m.zones, m.areas = m.zones[:0], m.areas[:0]
		cv.dim(p, 0.3)
		retroHelp(m, cv, p)
	}
	retroFooter(m, cv, p)
	return cv.render(p)
}

// retroTopBar: the inverse-video menu line
func retroTopBar(m *model, cv *retroCanvas, p *retroPal, tag string) {
	W := cv.w
	bar := lerp3(p.bg, th.C, 0.92)
	cv.fill(0, 0, W, 1, bar)
	x := cv.textOn(0, 0, " ■ "+strings.ToUpper(AppName)+" ", p.bg, th.A, true)
	x = cv.textOn(x, 0, " "+tag+" ", p.bg, th.B, true)
	dot := p.play
	if !m.playing {
		dot = lerp3(bar, p.bg, 0.5)
	}
	r := strings.ToUpper(th.Name) + "  " + time.Now().Format("15:04") + " "
	rx := W - runewidth.StringWidth(r) - 2
	if rx > x+2 {
		cv.text(rx, 0, "■", dot, false)
		cv.text(rx+2, 0, r, p.bg, true)
	}
	if mid := "DIGITAL AUDIO TERMINAL"; rx-x > len(mid)+6 {
		cv.text(x+(rx-x-len(mid))/2, 0, mid, lerp3(bar, p.bg, 0.72), false)
	}
}

// retroPane: a file-manager pane — the frame, the inverse title, a note in the
// bottom border
func retroPane(cv *retroCanvas, p *retroPal, x, y, w, h int, title, note string, focused bool) {
	col, tfg, tbg := p.frameOff, p.text, lerp3(p.bg, th.C, 0.45)
	if focused {
		col, tfg, tbg = p.frame, p.bg, th.A
	}
	cv.frame(x, y, w, h, col)
	cv.caption(x, y, w, title, tfg, tbg)
	if note != "" && w >= len(note)+8 {
		cv.text(x+w-3-len(note), y+h-1, " "+note+" ", col, false)
	}
}

func retroMain(m *model, cv *retroCanvas, p *retroPal) {
	W, H := cv.w, cv.h
	dH := retroDeckH(H, false)
	py, ph := 1, H-3-dH
	plW := max(22, min(38, W*3/10))
	trW := W - plW
	retroTopBar(m, cv, p, "TAPE DECK")

	rows := ph - 2
	hdr := 0
	if rows >= 7 {
		hdr = 1
	}
	hcol := lerp3(p.bg, th.B, 0.7)

	// playlists
	ls := m.lists()
	retroPane(cv, p, 0, py, plW, ph, "PLAYLISTS", fmt.Sprintf("%d/%d", min(len(ls), m.plCur+1), len(ls)), m.focus == 0 && m.input != inAddTo)
	if hdr == 1 {
		cv.text(3, py+1, "NAME", hcol, false)
		cv.text(plW-2-6, py+1, "TRACKS", hcol, false)
	}
	for i, ln := range m.panelPlaylists(1, py+1+hdr, plW-2, rows-hdr) {
		cv.ansi(1, py+1+hdr+i, plW-2, ln, p)
	}
	m.addArea("pl", 0, py, plW, ph)

	// tracks of the selected playlist
	pl := m.curList()
	thdr := 0
	if hdr == 1 && m.input != inAddTo && pl != nil && len(pl.Tracks) > 0 && pl.Kind == "" {
		thdr = 1
	}
	title, lines := m.panelTracks(plW+1, py+1+thdr, trW-2, rows-thdr)
	note := ""
	if pl != nil && len(pl.Tracks) > 0 && m.input != inAddTo {
		note = fmt.Sprintf("%d/%d", min(len(pl.Tracks), m.trCur+1), len(pl.Tracks))
		if d := listDur(pl.Tracks); d != "" && trW >= 40 {
			note = d + " " + note
		}
	}
	focused := m.focus == 1 || m.input == inAddTo
	retroPane(cv, p, plW, py, trW, ph, title, note, focused)
	if thdr == 1 {
		cv.text(plW+3, py+1, "No", hcol, false)
		cv.text(plW+6, py+1, "TITLE", hcol, false)
		cv.text(plW+trW-1-5, py+1, "TIME", hcol, false)
	}
	for i, ln := range lines {
		if i >= rows-thdr {
			break
		}
		cv.ansi(plW+1, py+1+thdr+i, trW-2, ln, p)
	}
	m.addArea("tr", plW, py, trW, ph)
	// the scroll bar in the right border
	if vis := rows - thdr; pl != nil && m.input != inAddTo && len(pl.Tracks) > vis && vis >= 3 {
		col := p.frameOff
		if focused {
			col = p.frame
		}
		n := len(pl.Tracks)
		th2 := max(1, vis*vis/n)
		pos := min(vis-th2, m.trOff*(vis-th2)/max(1, n-vis)+0)
		if m.trOff > 0 && pos == 0 && vis-th2 > 0 {
			pos = 1
		}
		for j := 0; j < vis; j++ {
			r, cc := '░', lerp3(p.bg, col, 0.55)
			if j >= pos && j < pos+th2 {
				r, cc = '█', col
			}
			cv.set(plW+trW-1, py+1+thdr+j, r, cc, false)
		}
	}

	retroDeck(m, cv, p, 0, H-2-dH, W, dH, "TAPE DECK")
	m.addArea("vol", 0, H-2-dH, W, dH)
}

// retroSettings: a BIOS-like setup screen — the list on the left, a test card
// with the palette of the theme on the right, the deck below
func retroSettings(m *model, cv *retroCanvas, p *retroPal) {
	W, H := cv.w, cv.h
	retroTopBar(m, cv, p, "SETUP")
	py := 1
	var ph int
	if H < 24 { // no room for the deck: one row of it
		ph = H - 4
		retroStrip(m, cv, p, H-3)
		m.addArea("vol", 0, H-3, W, 1)
	} else {
		dH := retroDeckH(H, true)
		ph = H - 3 - dH
		retroDeck(m, cv, p, 0, H-2-dH, W, dH, "TAPE DECK")
		m.addArea("vol", 0, H-2-dH, W, dH)
	}
	retroPane(cv, p, 0, py, W, ph, "SETUP UTILITY", "", true)
	sw := 0
	if W >= 96 && ph >= 8 {
		sw = min(46, W/3)
	}
	lw := W - 2
	if sw > 0 {
		lw = W - 3 - sw
		sx := 1 + lw
		for j := 1; j < ph-1; j++ {
			cv.set(sx, py+j, '║', p.frame, false)
		}
		cv.set(sx, py, '╦', p.frame, false)
		cv.set(sx, py+ph-1, '╩', p.frame, false)
		retroTestCard(cv, p, sx+2, py+1, sw-2, ph-2)
	}
	for i, ln := range m.panelSettings(1, py+1, lw, ph-2) {
		if i >= ph-2 {
			break
		}
		cv.ansi(1, py+1+i, lw, ln, p)
	}
	m.addArea("set", 1, py+1, lw, ph-2)
}

// retroTestCard: color bars and the palette of the current theme
func retroTestCard(cv *retroCanvas, p *retroPal, x, y, w, rows int) {
	cols := [][3]float64{p.text, th.A, th.B, p.play, th.C, p.dim, p.deep}
	names := []string{"TEXT", "A", "B", "PLAY", "C", "DIM", "DEEP"}
	cv.text(x, y, trunc("TEST CARD · "+strings.ToUpper(th.Name), w), th.B, true)
	list := len(cols)
	bars := rows - 2 - list - 1
	if bars < 3 {
		bars, list = rows-2, 0
	}
	bars = min(bars, max(3, w/4))
	bw := max(1, w/len(cols))
	for j := 0; j < bars; j++ {
		for i, c := range cols {
			switch {
			case j == bars-1 && bars >= 4: // the lower strip: the same colors backwards, darker
				cv.fill(x+i*bw, y+2+j, bw, 1, lerp3(p.bg, cols[len(cols)-1-i], 0.55))
			default:
				cv.fill(x+i*bw, y+2+j, bw, 1, c)
			}
		}
	}
	for i := 0; i < list; i++ {
		ly := y + 2 + bars + 1 + i
		cv.text(x, ly, "██", cols[i], false)
		cv.text(x+3, ly, names[i], p.text, false)
		cv.text(x+9, ly, hexs(cols[i]), p.dim, false)
	}
}

// retroHelp: the help as a dialog window with a shadow
func retroHelp(m *model, cv *retroCanvas, p *retroPal) {
	W, H := cv.w, cv.h
	w := min(W-4, 104)
	lines := m.helpLines(w - 2)
	if n := len(lines); n > 0 { // the last line (how to close) goes into the border
		lines = lines[:n-1]
	}
	maxH := H - 3
	for len(lines)+2 > maxH && len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	h := min(len(lines)+2, maxH)
	x, y := (W-w)/2, max(0, (H-2-h)/2)
	shadow := [3]float64{3, 4, 6}
	cv.fill(x+2, y+h, w, 1, shadow)
	cv.fill(x+w, y+1, 2, h, shadow)
	cv.clear(x, y, w, h)
	cv.frame(x, y, w, h, p.frame)
	cv.caption(x, y, w, "HELP", p.bg, th.A)
	for i := 0; i < h-2 && i < len(lines); i++ {
		cv.ansi(x+1, y+1+i, w-2, lines[i], p)
	}
	if hint := " " + trunc(strings.TrimSpace(T("h.close")), w-8) + " "; w >= 20 {
		cv.text(x+(w-runewidth.StringWidth(hint))/2, y+h-1, hint, th.B, false)
	}
}

// retroFooter: the command line (prompt / status) and the function-key bar
func retroFooter(m *model, cv *retroCanvas, p *retroPal) {
	W, H := cv.w, cv.h
	l1, l2 := m.footerLines(0, H-2, H-1, W)
	cv.clear(0, H-2, W, 2)
	if m.input == inNone && m.busy == "" && !m.downloads.working() && !(m.status != "" && time.Since(m.statusAt) < 6*time.Second) {
		x := cv.text(1, H-2, "A:\\TAPE>", p.dim, false)
		if lowPerfOn || time.Now().UnixMilli()/500%2 == 0 { // the blinking block cursor
			cv.text(x, H-2, "█", th.B, false)
		}
	} else {
		cv.ansi(0, H-2, W, l1, p)
	}
	cv.ansi(0, H-1, W, l2, p)
	cv.rowBg(H-1, lerp3(p.bg, th.C, 0.2))
}

// ---------------- karaoke ----------------

// retroKaraoke: the karaoke machine — the deck on top, a teletext header, the
// lyrics below in big blocky letters, the sung part of the line filling up
func retroKaraoke(m *model, cv *retroCanvas, p *retroPal) {
	W, H := cv.w, cv.h
	dH := max(6, min(13, (H-3)*3/10+2))
	retroDeck(m, cv, p, 0, 0, W, dH, "KARAOKE DECK")
	m.addArea("vol", 0, 0, W, H)

	t := m.nowPlaying()
	var l *lyrics
	if t != nil {
		l = m.lyr[trackKey(*t)]
	}
	hy := dH
	cv.fill(0, hy, W, 1, p.bar)
	x := cv.textOn(0, hy, " "+G.Note+" KARAOKE ", p.bg, th.A, true)
	if l != nil && len(l.lines) > 0 && !l.synced {
		x = cv.textOn(x, hy, " "+T("lyricsPlain")+" ", p.bg, th.B, false)
	}
	size := "↑↓ " + T("lyrSizeHint") + " " + strconv.Itoa(lyrSize(m.cfg)) + "/" + strconv.Itoa(lyrSizes) + " "
	leave := Tf("karaokeHint", keyLabel(bindings["karaoke"])) + " · "
	if w := runewidth.StringWidth(leave + size); x+w+2 <= W {
		rx := cv.text(W-w, hy, leave, p.dim, false)
		cv.text(rx, hy, size, p.text, false)
	} else if w := runewidth.StringWidth(size); x+w+2 <= W {
		cv.text(W-w, hy, size, p.text, false)
	}

	ly, n := hy+1, H-2-hy-1
	note := ""
	switch {
	case t == nil:
		note = T("karaokeIdle")
	case l == nil:
		note = T("lyricsLoading")
		if !lowPerfOn {
			note = spinner() + " " + note
		}
	case len(l.lines) == 0:
		note = T("lyricsNone")
	}
	if note == "" {
		retroLyrics(m, cv, p, l, 0, ly, W, n)
		return
	}
	// nothing to sing: the note, and the spectrum as a big LED wall
	note = trunc(note, W-4)
	ny := ly + n/4
	if n < 8 {
		ny = ly + max(0, n/2-1)
	}
	cv.text((W-runewidth.StringWidth(note))/2, ny, note, p.text, true)
	hint := trunc(Tf("karaokeHint", keyLabel(bindings["karaoke"])), W-4)
	cv.text((W-runewidth.StringWidth(hint))/2, ny+1, hint, p.dim, false)
	if rows := ly + n - (ny + 3) - 1; rows >= 3 && t != nil {
		bw := max(2, min(8, (W-12)/eqBars-1))
		sw := eqBars*(bw+1) - 1
		rows = min(rows, 16)
		retroSpectrum(m, cv, p, (W-sw)/2, ly+n-1-rows, eqBars, bw, rows)
	}
}

// retroSung: how much of line i is already sung, 0…1
func retroSung(m *model, l *lyrics, i int) float64 {
	if i < 0 || i >= len(l.lines) {
		return 0
	}
	n := float64(len(l.lines))
	var a, b float64
	if l.synced {
		a = l.lines[i].at
		b = a + 5
		if i+1 < len(l.lines) {
			b = l.lines[i+1].at
		} else if m.dur > a {
			b = math.Min(b, m.dur)
		}
		b = math.Min(b, a+12) // a long pause after the line is not singing
	} else {
		if m.dur <= 0 {
			return 0
		}
		a, b = float64(i)*m.dur/n, float64(i+1)*m.dur/n
	}
	if b <= a {
		return 1
	}
	return math.Max(0, math.Min(1, (m.pos-a)/(b-a)))
}

// retroLyrics draws the lyrics into x, y, w × n: the line being sung big in the
// middle and filling with color from the left, the others around it
func retroLyrics(m *model, cv *retroCanvas, p *retroPal, l *lyrics, x, y, w, n int) {
	if n < 1 {
		return
	}
	cur := l.current(m.pos, m.dur)
	ci := max(0, cur)
	note := retroG("♪", "♫")
	text := func(i int) string {
		if i < 0 || i >= len(l.lines) {
			return ""
		}
		if s := sanitize(l.lines[i].text); s != "" {
			return s
		}
		return note
	}
	frac := 0.0
	if cur >= 0 {
		frac = retroSung(m, l, cur)
	}
	sungCol := func(k float64) [3]float64 { return lerp3(th.A, th.B, k) }
	idle := lerp3(p.bg, p.text, 0.4)
	size := lyrSize(m.cfg)
	s := text(ci)
	top, blockH := 0, 1

	big := false
	if size >= 3 && n >= 5 {
		room, px := max(n/2, min(n-2, 5)), 14
		if size == 4 {
			room, px = n-2, 18
		}
		if face := fitFace(s, px, w-4, room); face != nil {
			big = true
			rows := bigText(face, s, w-4)
			total := 0
			blockH = 0
			for _, br := range rows {
				total += br.width
				blockH += br.alpha.Bounds().Dy() / 2
			}
			top = max(0, (n-blockH)/2)
			sung, acc, by := frac*float64(total), 0.0, y+top
			const thr = 140
			for _, br := range rows {
				bw, bh := br.alpha.Bounds().Dx(), br.alpha.Bounds().Dy()
				x0 := (bw - br.width) / 2
				lim := float64(x0) + math.Max(0, math.Min(float64(br.width), sung-acc))
				acc += float64(br.width)
				lvl := func(px, py int) int { // 2 = ink, 1 = the soft edge of a stroke
					if px < 0 || py < 0 || px >= bw || py >= bh {
						return 0
					}
					switch a := br.alpha.AlphaAt(px, py).A; {
					case a > thr:
						return 2
					case a > thr/2:
						return 1
					}
					return 0
				}
				for r := 0; r < bh/2; r++ {
					for cx := 0; cx < bw; cx++ {
						base := idle
						if float64(cx) < lim {
							base = sungCol(float64(cx) / float64(max(1, bw-1)))
						}
						var col [2][3]float64
						var set [2]bool
						for h := 0; h < 2; h++ {
							switch v := lvl(cx, r*2+h); {
							case v == 2:
								col[h], set[h] = base, true
							case v == 1:
								col[h], set[h] = lerp3(p.bg, base, 0.5), true
							case lvl(cx-1, r*2+h-1) == 2: // a hard shadow: the letters stand out like blocks
								col[h], set[h] = lerp3(p.bg, base, 0.2), true
							}
						}
						switch {
						case set[0] && set[1]:
							cv.put(x+2+cx, by+r, retroCell{r: '▀', fg: col[0], bg: col[1], hasBg: true})
						case set[0]:
							cv.put(x+2+cx, by+r, retroCell{r: '▀', fg: col[0]})
						case set[1]:
							cv.put(x+2+cx, by+r, retroCell{r: '▄', fg: col[1]})
						}
					}
				}
				by += bh / 2
			}
		}
	}
	if !big { // one row of text on a bar that fills from the left
		if size >= 2 {
			if sp := strings.Join(strings.Split(s, ""), " "); runewidth.StringWidth(sp) <= w-6 {
				s = sp
			}
		}
		s = runewidth.Truncate(s, w-6, "…")
		sw := runewidth.StringWidth(s)
		top = max(0, (n-1)/2)
		bx := x + (w-sw-2)/2
		lit := int(frac*float64(sw+2) + 0.5)
		cells := []rune(" " + s + " ")
		cx := 0
		for _, r := range cells {
			rw := runewidth.RuneWidth(r)
			if rw == 0 {
				continue
			}
			if cx < lit {
				cv.textOn(bx+cx, y+top, string(r), p.bg, sungCol(float64(cx)/float64(max(1, sw+1))), true)
			} else {
				cv.textOn(bx+cx, y+top, string(r), p.text, lerp3(p.bg, th.C, 0.3), true)
			}
			cx += rw
		}
	}

	// the lines around: sung ones above, the coming ones below
	gap := 0
	if big && n >= 9 {
		gap = 1
	}
	small := func(i, yy, dist int) {
		s := trunc(text(i), w-4)
		if s == "" || yy < y || yy >= y+n {
			return
		}
		fade := math.Max(0.16, 0.72-0.13*float64(dist-1))
		col := lerp3(p.bg, p.text, fade)
		if i < ci {
			col = lerp3(p.bg, lerp3(th.C, th.A, 0.4), fade*0.85)
		}
		cv.text(x+(w-runewidth.StringWidth(s))/2, yy, s, col, false)
	}
	for k, yy := 1, y+top-1-gap; yy >= y; k, yy = k+1, yy-1-gap {
		small(ci-k, yy, k)
	}
	for k, yy := 1, y+top+blockH+gap; yy < y+n; k, yy = k+1, yy+1+gap {
		small(ci+k, yy, k)
	}
	// before the first line: the count-in lamps
	if cur < 0 && l.synced && len(l.lines) > 0 && top >= 1 {
		if left := int(math.Ceil(l.lines[0].at - m.pos)); left > 0 && left <= 5 {
			dots := strings.TrimSpace(strings.Repeat("■ ", left))
			cv.text(x+(w-runewidth.StringWidth(dots))/2, y+top-1, dots, retroAmber, true)
		}
	}
}
