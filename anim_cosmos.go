package main

import (
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

// Greeting and farewell of the "cosmos" style (Observatory).
//
//	greeting · hyperspace — stars stretch into streaks rushing out of the centre, the
//	           ship drops out of warp and they shrink back to points, a planet with a
//	           lit limb rises, BLANKCLOUD lights up star by star as a constellation,
//	           the greeting under it, then the interface halves slide in from the sides
//	farewell · the halves drift apart, the goodbye hangs among the stars, the stars
//	           stretch again, everything jumps to warp and one last star fades
//
// Depth comes from one star field: every star has a resting place on the screen
// and travels along its ray from the centre; the distance grows exponentially
// with the way flown, which is what a flight straight ahead looks like.
const (
	cosmosIntroDur = 3200 * time.Millisecond
	cosmosOutroDur = 2100 * time.Millisecond
)

func animCosmos(m *model, ui string, W int) string {
	a := m.anim
	H := m.h
	if a == nil || H <= 0 {
		return ui
	}
	t := a.progress()
	cw := max(10, W-1) // one spare column: never touch the last one
	uiLines := strings.Split(ui, "\n")
	for len(uiLines) < H {
		uiLines = append(uiLines, "")
	}
	uiLines = uiLines[:H]
	half := cw / 2
	cv := newACanvas(cw, H)
	off, uiK, seam := 0, 1.0, 0.0 // how far each half is pushed out, its brightness, the seam light
	if !a.closing {
		if t >= 0.965 {
			return strings.Join(uiLines, "\n") // docked: the interface itself, cell for cell
		}
		cosmosAnimIntro(cv, a, t)
		k := clamp01((t - 0.74) / 0.225)
		e := 1 - math.Pow(1-k, 3) // fast approach, soft docking
		off = int(math.Ceil((1 - e) * float64(half+1)))
		uiK = 0.3 + 0.7*e
		seam = 1 - e*e
	} else {
		k := clamp01(t / 0.36)
		e := math.Pow(k, 2.3) // a slow start, then away
		off = int(e*float64(half+1) + 0.5)
		if off <= 0 {
			return strings.Join(uiLines, "\n") // the farewell starts from the interface
		}
		cosmosAnimOutro(cv, a, t)
		uiK = 1 - 0.7*e
		seam = 1 - e
	}
	return strings.Join(cosmosAnimSlide(uiLines, cv, off, uiK, seam), "\n")
}

// ---------- the scenes ----------

// cosmosAnimIntro: warp, drop-out, planet rise, constellation, greeting
func cosmosAnimIntro(cv *acanvas, a *animState, t float64) {
	cw, H := cv.w, cv.h
	const vmax = 6.4
	speed := func(x float64) float64 {
		return vmax*smooth(0, 0.06, x)*(1-smooth(0.12, 0.29, x)) + 0.04
	}
	rem := cosmosAnimIntegral(speed, t, 1) // the way still to fly, in screen crossings
	stretch := 0.11 * (speed(t) - 0.04) / vmax
	out := 1 - smooth(0.78, 0.95, t) // the scene makes room for the interface
	flash := smooth(0.19, 0.25, t) * (1 - smooth(0.25, 0.36, t))
	clock := t * cosmosIntroDur.Seconds()
	cosmosAnimField(cv, a.seed+1, 0, 0, smooth(0.18, 0.38, t)*out, 0, clock, false) // the still, distant sky
	cosmosAnimField(cv, a.seed, -rem, stretch, smooth(0, 0.05, t)*out, flash, clock, true)

	cosmosAnimPlanet(cv, smooth(0.2, 0.47, t), smooth(0.2, 0.29, t)*out)

	// the constellation and the words, in the sky above the planet
	lw, gap, lh, ok := cosmosAnimLogoSize(cw, H)
	sky := float64(H) * 0.7
	big := spaced(greeting(), cw-4)
	if !ok {
		y := max(0, int(sky/2)-1)
		cv.text(spaced("BLANKCLOUD", cw-2), -1, y, th.A, th.B, smooth(0.32, 0.46, t)*out, -100, -1)
		cv.text(big, -1, min(H-1, y+2), th.B, th.A, smooth(0.48, 0.58, t)*out, -100, -1)
		return
	}
	block := lh + 4 // logo, a gap, the greeting, a gap, the sub line
	y0 := max(1, int((sky-float64(block))/2+0.5))
	tw := 10*lw + 9*gap
	x0 := (cw - tw) / 2
	la := out
	cosmosAnimDim(cv, x0-2, y0-1, tw+4, lh+2, 0.85*smooth(0.28, 0.4, t)*la)
	cosmosAnimLogo(cv, a.seed, x0, y0, lw, gap, lh, t, la)
	ta := smooth(0.49, 0.59, t) * out
	gw := runewidth.StringWidth(big)
	cosmosAnimDim(cv, (cw-gw)/2-2, y0+lh+1, gw+4, 1, 0.9*ta)
	sweep := -10 + smooth(0.54, 0.72, t)*float64(cw+20)
	cv.text(big, -1, y0+lh+1, th.B, th.A, ta, sweep, -1)
	if y0+lh+3 < int(sky) {
		sub := T("an.sub")
		sa := smooth(0.55, 0.64, t) * out
		sw := runewidth.StringWidth(sub)
		cosmosAnimDim(cv, (cw-sw)/2-2, y0+lh+3, sw+4, 1, 0.9*sa)
		cv.text(sub, -1, y0+lh+3, mustHex(th.Dim), lerp3(mustHex(th.Dim), th.A, 0.5), sa, -100, -1)
	}
}

// cosmosAnimOutro: the goodbye among the stars, the jump, the last star
func cosmosAnimOutro(cv *acanvas, a *animState, t float64) {
	cw, H := cv.w, cv.h
	const vmax = 6.5
	ramp := func(x float64) float64 { return smooth(0.44, 0.9, x) }
	speed := func(x float64) float64 { return 0.04 + vmax*ramp(x)*ramp(x) }
	flown := cosmosAnimIntegral(speed, 0, t)
	flash := smooth(0.78, 0.86, t) * (1 - smooth(0.88, 0.96, t))
	cosmosAnimField(cv, a.seed, flown, 0.14*ramp(t), 1-smooth(0.9, 0.97, t), flash, t*cosmosOutroDur.Seconds(), false)

	bye := spaced(T("an.bye"), cw-4)
	ba := smooth(0.14, 0.3, t) * (1 - smooth(0.56, 0.72, t))
	by := max(0, H/2-1)
	bw := runewidth.StringWidth(bye)
	cosmosAnimDim(cv, (cw-bw)/2-2, by, bw+4, 1, 0.9*ba)
	cv.text(bye, -1, by, th.B, th.A, ba, -10+smooth(0.2, 0.5, t)*float64(cw+20), -1)
	if H >= 6 {
		sub := T("an.byeSub")
		sa := smooth(0.22, 0.36, t) * (1 - smooth(0.54, 0.68, t))
		sw := runewidth.StringWidth(sub)
		cosmosAnimDim(cv, (cw-sw)/2-2, by+2, sw+4, 1, 0.9*sa)
		cv.text(sub, -1, by+2, mustHex(th.Dim), lerp3(mustHex(th.Dim), th.A, 0.5), sa, -100, -1)
	}

	// the last star: where we came from, shrinking behind us
	ka := smooth(0.76, 0.87, t) * (1 - smooth(0.9, 0.995, t))
	if ka <= 0.01 {
		return
	}
	cx, cy := cw/2, H/2
	arm := int(ka*math.Min(float64(cw)/7, 14) + 0.5)
	hot := lerp3(th.A, white, 0.6)
	for i := 1; i <= arm; i++ {
		f := ka * math.Pow(1-float64(i)/float64(arm+1), 1.6)
		cv.set(cx-i, cy, '─', anFade(hot, f))
		cv.set(cx+i, cy, '─', anFade(hot, f))
		if i <= arm/3 {
			fv := ka * math.Pow(1-float64(i)/float64(arm/3+1), 1.4)
			cv.set(cx, cy-i, '│', anFade(hot, fv))
			cv.set(cx, cy+i, '│', anFade(hot, fv))
		}
	}
	r := '·'
	switch {
	case ka > 0.55:
		r = []rune(G.Star)[0]
	case ka > 0.25:
		r = '•'
	}
	cv.set(cx, cy, r, anFade(white, 0.25+0.75*ka))
}

// cosmosAnimIntegral: ∫ f over [a, b]
func cosmosAnimIntegral(f func(float64) float64, a, b float64) float64 {
	const n = 96
	s, h := 0.0, (b-a)/n
	for i := 0; i < n; i++ {
		s += f(a + (float64(i)+0.5)*h)
	}
	return s * h
}

// ---------- the star field ----------

// cosmosADots: a layer of Braille dots (2 × 4 per cell), one color per cell —
// thin lines at any angle. On the classic console it falls back to line glyphs.
type cosmosADots struct {
	w, h int
	bits []uint8
	lum  []float64
	col  [][3]float64
	dir  []rune
}

func cosmosAnimNewDots(w, h int) *cosmosADots {
	n := w * h
	return &cosmosADots{w: w, h: h, bits: make([]uint8, n), lum: make([]float64, n), col: make([][3]float64, n), dir: make([]rune, n)}
}

var cosmosAnimBit = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// dot lights one dot (x in 0…2w, y in 0…4h); the brightest dot colors the cell
func (d *cosmosADots) dot(x, y int, col [3]float64, k float64, dir rune) {
	if x < 0 || y < 0 || x >= d.w*2 || y >= d.h*4 || k <= 0.02 {
		return
	}
	i := (y>>2)*d.w + x>>1
	d.bits[i] |= cosmosAnimBit[y&3][x&1]
	if k > d.lum[i] {
		d.lum[i], d.col[i], d.dir[i] = k, col, dir
	}
}

// line from (x0,y0) to (x1,y1) in dots; color and brightness run from c0·k0 to c1·k1
func (d *cosmosADots) line(x0, y0, x1, y1 float64, c0, c1 [3]float64, k0, k1 float64) {
	dx, dy := x1-x0, y1-y0
	adx, ady := math.Abs(dx), math.Abs(dy)
	dir := '/'
	switch {
	case ady <= adx*0.42:
		dir = '─'
	case adx <= ady*0.42:
		dir = '│'
	case dx*dy > 0:
		dir = '\\'
	}
	n := int(math.Min(math.Max(adx, ady), float64(2*(d.w+2*d.h)))) + 1
	for i := 0; i <= n; i++ {
		f := float64(i) / float64(n)
		d.dot(int(math.Floor(x0+dx*f)), int(math.Floor(y0+dy*f)), lerp3(c0, c1, f), k0+(k1-k0)*f, dir)
	}
}

// flush puts the layer on the canvas
func (d *cosmosADots) flush(cv *acanvas) {
	for i, b := range d.bits {
		if b == 0 {
			continue
		}
		r := rune(0x2800 + int(b))
		if legacyConsole {
			r = '·'
			if d.dir[i] != 0 && (b&(b-1)) != 0 {
				r = d.dir[i]
			}
		}
		cv.set(i%d.w, i/d.w, r, anFade(d.col[i], d.lum[i]))
	}
}

// cosmosAnimField draws the stars. shift = the way flown in screen crossings (the
// distance from the centre grows exponentially with it), stretch = the length of the
// streaks, wrap = stars that leave the screen come back from the centre (flight)
// or are gone for good (the jump).
func cosmosAnimField(cv *acanvas, seed int64, shift, stretch, alpha, flash, clock float64, wrap bool) {
	if alpha <= 0.01 {
		return
	}
	W, H := cv.w, cv.h
	dl := cosmosAnimNewDots(W, H)
	cx, cy := float64(W), float64(H)*2 // the centre, in dots
	const dmin = 1.5
	dmax := math.Hypot(cx, cy) * 1.02
	span := math.Log(dmax / dmin)
	rng := rand.New(rand.NewSource(seed))
	n := min(900, max(70, W*H/14))
	star := []rune(G.Star)[0]
	type glyph struct {
		x, y int
		r    rune
		col  [3]float64
	}
	var pts []glyph
	for i := 0; i < n; i++ {
		rx, ry := rng.Float64()*cx*2-cx, rng.Float64()*cy*2-cy
		mag, tint, hue := rng.Float64(), rng.Float64(), rng.Float64()
		d0 := math.Max(dmin, math.Hypot(rx, ry))
		ux, uy := rx/d0, ry/d0
		if d0 <= dmin {
			ux, uy = 1, 0
		}
		f := math.Log(d0/dmin)/span + shift
		depth := 1.0
		if wrap {
			// an endless stream: evenly spread in depth, so that it looks the
			// same however far we have flown; the far ones (near the centre) are faint
			f = float64(i)/float64(n) + mag*0.37 + shift
			f -= math.Floor(f)
			lo := 0.22 + 0.3*(1-clamp01(stretch/0.08)) // at rest the far ones go out: no clump in the middle
			depth = smooth(lo, lo+0.4, f)
			if depth < 0.04 {
				continue
			}
		} else if f-stretch > 1.02 {
			continue
		}
		body := th.A
		switch {
		case hue < 0.3:
			body = th.B
		case hue < 0.45:
			body = th.C
		}
		head := lerp3(lerp3(white, body, 0.45*tint), white, flash)
		al := alpha * (0.3 + 0.7*mag) * depth
		dh := dmin * math.Exp(f*span)
		dt := dmin * math.Exp(math.Max(0, f-stretch)*span)
		if dh-dt < 1.6 { // at rest: a point that twinkles
			tw := 0.72 + 0.28*math.Sin(clock*4.5+float64(i)*1.7)
			x, y := cx+ux*dh, cy+uy*dh
			switch {
			case mag < 0.5 || depth < 0.5:
				dl.dot(int(math.Floor(x)), int(math.Floor(y)), head, al*tw*1.3, 0)
			case mag < 0.94:
				pts = append(pts, glyph{int(math.Floor(x / 2)), int(math.Floor(y / 4)), '·', anFade(head, al*tw)})
			default:
				pts = append(pts, glyph{int(math.Floor(x / 2)), int(math.Floor(y / 4)), star, anFade(head, al*tw)})
			}
			continue
		}
		far := 0.45 + 0.55*clamp01(f) // faster and brighter towards the edge
		tail := lerp3(body, white, 0.5*flash)
		dl.line(cx+ux*dt, cy+uy*dt, cx+ux*dh, cy+uy*dh, tail, head, al*far*0.2, math.Min(1, al*far*1.5+0.3*flash))
	}
	dl.flush(cv)
	for _, p := range pts {
		cv.set(p.x, p.y, p.r, p.col)
	}
}

// cosmosAnimDim quiets the sky inside a box so that what is drawn there reads
func cosmosAnimDim(cv *acanvas, x0, y0, w, h int, k float64) {
	if k <= 0 {
		return
	}
	k = clamp01(k)
	for y := max(0, y0); y < min(cv.h, y0+h); y++ {
		for x := max(0, x0); x < min(cv.w, x0+w); x++ {
			c := &cv.c[y*cv.w+x]
			if c.r == ' ' && !c.hasBg {
				continue
			}
			c.fg = lerp3(c.fg, animBG, k)
			if c.hasBg {
				c.bg = lerp3(c.bg, animBG, k)
			}
		}
	}
}

// ---------- the planet ----------

// cosmosAnimPlanet: the limb of a huge planet coming up from below, lit from the
// upper left, with a thin glowing atmosphere. rise 0 = under the edge … 1 = up.
func cosmosAnimPlanet(cv *acanvas, rise, alpha float64) {
	if alpha <= 0.01 || rise <= 0 {
		return
	}
	W, H := float64(cv.w), float64(cv.h)*2 // square units: a cell wide, half a row tall
	R := math.Max(W*0.62, H*0.95)
	vis := math.Max(5, H*0.27) // how much of it shows in the end
	glow := math.Max(2.2, vis*0.3)
	top := H + glow - (vis+glow)*rise
	cx, cy := W*0.57, top+R
	limb := math.Max(1.1, vis*0.13)
	air := lerp3(th.A, th.B, 0.3)
	rim := lerp3(th.A, white, 0.6)
	for sy := int(math.Floor(top - glow)); sy < cv.h*2; sy++ {
		if sy < 0 {
			continue
		}
		for x := 0; x < cv.w; x++ {
			dx, dy := float64(x)+0.5-cx, float64(sy)+0.5-cy
			d := math.Hypot(dx, dy)
			if d > R+glow {
				continue
			}
			// the sun is up and to the left: the limb fades towards the right
			lit := 0.16 + 0.84*smooth(0.75, -0.55, dx/(W*0.5))
			if d > R {
				g := 1 - (d-R)/glow
				g = g * g * 0.5 * lit * alpha
				if g < 0.035 {
					continue
				}
				cv.px(x, sy, anFade(air, g))
				continue
			}
			depth := R - d
			e := math.Exp(-depth / limb)
			// faint cloud bands that follow the curve
			band := 0.5 + 0.5*math.Sin(depth*0.9+math.Sin(dx*0.07)*1.4)
			body := lerp3(animBG, th.C, (0.1+0.16*band)*lit*math.Exp(-depth/(vis*0.9)))
			body = lerp3(body, air, 0.35*lit*math.Exp(-depth/(limb*3.5)))
			cv.px(x, sy, anFade(lerp3(body, rim, e*lit), alpha))
		}
	}
}

// ---------- the constellation ----------

// a letter as a constellation: stars on a 4 × 6 field and the lines between them
type cosmosAnimGlyph struct {
	n [][2]float64
	e [][2]int
}

var cosmosAnimFont = map[rune]cosmosAnimGlyph{
	'B': {[][2]float64{{0, 0}, {2.8, 0}, {4, 1.4}, {2.8, 3}, {0, 3}, {4, 4.6}, {2.8, 6}, {0, 6}},
		[][2]int{{0, 1}, {1, 2}, {2, 3}, {4, 3}, {3, 5}, {5, 6}, {7, 6}, {0, 4}, {4, 7}}},
	'L': {[][2]float64{{0, 0}, {0, 6}, {4, 6}}, [][2]int{{0, 1}, {1, 2}}},
	'A': {[][2]float64{{0, 6}, {2, 0}, {4, 6}, {0.8, 3.6}, {3.2, 3.6}},
		[][2]int{{0, 3}, {3, 1}, {1, 4}, {4, 2}, {3, 4}}},
	'N': {[][2]float64{{0, 6}, {0, 0}, {4, 6}, {4, 0}}, [][2]int{{0, 1}, {1, 2}, {2, 3}}},
	'K': {[][2]float64{{0, 0}, {0, 3}, {0, 6}, {4, 0}, {4, 6}}, [][2]int{{0, 1}, {1, 2}, {1, 3}, {1, 4}}},
	'C': {[][2]float64{{4, 1.2}, {2.8, 0}, {1.2, 0}, {0, 1.5}, {0, 4.5}, {1.2, 6}, {2.8, 6}, {4, 4.8}},
		[][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}, {6, 7}}},
	'O': {[][2]float64{{1.2, 0}, {2.8, 0}, {4, 1.5}, {4, 4.5}, {2.8, 6}, {1.2, 6}, {0, 4.5}, {0, 1.5}},
		[][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}, {6, 7}, {7, 0}}},
	'U': {[][2]float64{{0, 0}, {0, 4.5}, {1.2, 6}, {2.8, 6}, {4, 4.5}, {4, 0}},
		[][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}}},
	'D': {[][2]float64{{0, 0}, {2.4, 0}, {4, 1.6}, {4, 4.4}, {2.4, 6}, {0, 6}},
		[][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 0}}},
}

// cosmosAnimLogoSize: the biggest letters (lw cells wide, lh rows tall, gap cells
// apart) that leave the sky some air
func cosmosAnimLogoSize(cw, H int) (lw, gap, lh int, ok bool) {
	if legacyConsole { // no Braille there: the block logo, lit star by star
		return 4, 0, 3, cw >= logoW+2 && H >= 9
	}
	for lw = 14; lw >= 4; lw-- {
		gap = max(1, (lw-2)/3)
		lh = max(3, int(float64(lw)*0.62+0.5))
		margin := 6
		if lw == 4 {
			margin = 2
		}
		if 10*lw+9*gap <= cw-margin && float64(lh) <= float64(H)*0.28 && lh+6 <= H {
			return lw, gap, lh, true
		}
	}
	return 0, 0, 0, false
}

// cosmosAnimLogo: the stars of BLANKCLOUD light up left to right, then thin
// lines run from star to star; a glint passes over the finished figure
func cosmosAnimLogo(cv *acanvas, seed int64, x0, y0, lw, gap, lh int, t, alpha float64) {
	if alpha <= 0.01 {
		return
	}
	const (
		first = 0.3  // the first star
		run   = 0.15 // … the last one this much later
		draw  = 0.06 // a line takes this long
	)
	if t < first {
		return
	}
	rng := rand.New(rand.NewSource(seed ^ 0x5eed))
	tw := 10*lw + 9*gap
	if legacyConsole {
		glint := float64(x0) - 8 + smooth(0.54, 0.7, t)*float64(tw+16)
		for _, c := range logoCells() {
			age := t - (first + run*float64(c.x)/logoW + rng.Float64()*0.05)
			if age < 0 {
				continue
			}
			col := lerp3(th.A, th.B, float64(c.x)/logoW)
			col = lerp3(col, white, 0.7*math.Max(0, 1-math.Abs(float64(x0+c.x)-glint)/4))
			r := c.r
			if age < 0.05 {
				r, col = '*', white
			}
			cv.set(x0+c.x, y0+c.y, r, anFade(col, alpha))
		}
		return
	}
	dl := cosmosAnimNewDots(cv.w, cv.h)
	bw, bh := float64(2*lw-1), float64(4*lh-1)
	glint := float64(x0) - 8 + smooth(0.54, 0.7, t)*float64(tw+16)
	star := []rune(G.Star)[0]
	type spark struct {
		x, y int
		r    rune
		k    float64
	}
	var sparks []spark
	for j, l := range logoWord {
		g := cosmosAnimFont[l]
		ox, oy := float64((x0+j*(lw+gap))*2), float64(y0*4)
		px := make([]float64, len(g.n))
		py := make([]float64, len(g.n))
		lit := make([]float64, len(g.n))
		for i, p := range g.n {
			px[i], py[i] = ox+p[0]/4*bw, oy+p[1]/6*bh
			lit[i] = first + run*(float64(j)+p[0]/4)/10 + rng.Float64()*0.03
		}
		colAt := func(x float64) [3]float64 {
			c := lerp3(th.A, th.B, clamp01((x/2-float64(x0))/float64(tw)))
			return lerp3(c, white, 0.2+0.6*math.Max(0, 1-math.Abs(x/2-glint)/5))
		}
		for _, e := range g.e {
			a, b := e[0], e[1]
			k := clamp01((t - math.Max(lit[a], lit[b]) - 0.012) / draw)
			if k <= 0 {
				continue
			}
			k = k * k * (3 - 2*k)
			ex, ey := px[a]+(px[b]-px[a])*k, py[a]+(py[b]-py[a])*k
			dl.line(px[a], py[a], ex, ey, colAt(px[a]), colAt(ex), 0.95*alpha, 0.95*alpha)
		}
		for i := range g.n {
			age := t - lit[i]
			if age < 0 {
				continue
			}
			dl.dot(int(px[i]), int(py[i]), white, alpha, 0)
			x, y := int(px[i])/2, int(py[i])/4
			switch {
			case age < 0.045: // it flares up …
				sparks = append(sparks, spark{x, y, star, alpha})
			case lw >= 7: // … and big letters keep their stars
				sparks = append(sparks, spark{x, y, star, alpha * 0.8})
			}
		}
	}
	dl.flush(cv)
	for _, s := range sparks {
		cv.set(s.x, s.y, s.r, anFade(white, s.k))
	}
}

// ---------- the interface halves ----------

// cosmosAnimSlide pushes the left half of the interface off to the left and the
// right half off to the right by off cells; the scene shows in the opening
func cosmosAnimSlide(ui []string, cv *acanvas, off int, k, seam float64) []string {
	cw, H := cv.w, cv.h
	half := cw / 2
	off = min(off, half+1)
	a, b := max(0, half-off), min(cw, half+off)
	// a line of light on both edges of the opening
	if seam > 0.02 {
		hot := lerp3(th.A, white, 0.35)
		for y := 0; y < H; y++ {
			v := 1 - math.Abs(float64(y)-float64(H-1)/2)/math.Max(1, float64(H)/2)
			col := anFade(hot, seam*(0.25+0.6*v))
			if a > 0 {
				cv.set(a, y, '│', col)
			}
			if b < cw {
				cv.set(b-1, y, '│', col)
			}
		}
	}
	out := make([]string, H)
	for y := 0; y < H; y++ {
		var sb strings.Builder
		if a > 0 {
			sb.WriteString(fadeANSI(cosmosAnimCut(ui[y], off, half), k))
		}
		sb.WriteString(cosmosAnimRow(cv, y, a, b))
		if b < cw {
			sb.WriteString(fadeANSI(cosmosAnimCut(ui[y], half, half+cw-b), k))
		}
		out[y] = sb.String()
	}
	return out
}

// cosmosAnimRow: cells a…b of a canvas row as ANSI
func cosmosAnimRow(cv *acanvas, y, a, b int) string {
	var sb strings.Builder
	styled := false
	for x := a; x < b; x++ {
		c := cv.c[y*cv.w+x]
		if c.r == ' ' && !c.hasBg {
			if styled {
				sb.WriteString("\x1b[0m")
				styled = false
			}
			sb.WriteByte(' ')
			continue
		}
		sb.WriteString("\x1b[0;38;2;" + anNums(c.fg))
		if c.hasBg {
			sb.WriteString(";48;2;" + anNums(c.bg))
		}
		sb.WriteString("m")
		sb.WriteRune(c.r)
		styled = true
	}
	if styled {
		sb.WriteString("\x1b[0m")
	}
	return sb.String()
}

// cosmosAnimCut: the cells from…to of an ANSI line, with the colors that are in
// force there, padded with spaces to exactly to−from cells
func cosmosAnimCut(s string, from, to int) string {
	if to <= from {
		return ""
	}
	var sb strings.Builder
	state := ""      // the SGR sequences in force
	started := false // something of the range is written
	col, done := 0, 0
	emit := func(str string, w int) {
		if !started {
			sb.WriteString(state)
			started = true
		}
		sb.WriteString(str)
		done += w
	}
	for i := 0; i < len(s) && col < to; {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j >= len(s) {
				break
			}
			seq := s[i : j+1]
			if s[j] == 'm' {
				switch p := s[i+2 : j]; {
				case p == "" || p == "0":
					state = ""
				case strings.HasPrefix(p, "0;"):
					state = seq
				default:
					state += seq
				}
				if started {
					sb.WriteString(seq)
				}
			}
			i = j + 1
			continue
		}
		if s[i] == 0x1b { // some other escape: drop the introducer
			i++
			continue
		}
		r, size := rune(s[i]), 1
		if r >= 0x80 {
			r, size = cosmosAnimRune(s[i:])
		}
		i += size
		w := runewidth.RuneWidth(r)
		switch {
		case w == 0:
			if started && col > from {
				sb.WriteRune(r)
			}
		case col >= from && col+w <= to:
			emit(string(r), w)
		default: // a wide glyph cut by the edge: blanks for the part inside
			if n := min(col+w, to) - max(col, from); n > 0 {
				emit(strings.Repeat(" ", n), n)
			}
		}
		col += w
	}
	if started {
		sb.WriteString("\x1b[0m")
	}
	if done < to-from {
		sb.WriteString(strings.Repeat(" ", to-from-done))
	}
	return sb.String()
}

// cosmosAnimRune: the first rune of s and its length in bytes
func cosmosAnimRune(s string) (rune, int) {
	for i, r := range s {
		if i == 0 {
			for j := 1; j <= len(s); j++ {
				if j == len(s) || s[j]&0xc0 != 0x80 {
					return r, j
				}
			}
		}
	}
	return ' ', 1
}
