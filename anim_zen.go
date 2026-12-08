package main

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

// "Ink & paper" — the greeting and the farewell of the zen style.
//
//	greeting · a brush draws an ensō in one stroke (thick where it starts, thin
//	           and open at the end), an ink drop falls into it and spreads in
//	           soft rings, the logo and the greeting soak into the paper from
//	           the middle outwards, then the interface seeps in as the ink dries
//	farewell · the interface washes away like ink in water (uneven patches,
//	           letters thin out into dots), a few petals fall, a small goodbye
//	           under a fading circle
//
// Nothing blinks: every value is a monotone function of the progress t.
const (
	zenIntroDur = 3200 * time.Millisecond
	zenOutroDur = 2200 * time.Millisecond
)

// the one signature color: a pale sakura petal
var zenAPetal = [3]float64{236, 172, 192}

// ---------- noise ----------

// zenAHash: a fixed pseudo-random 0…1 for a cell
func zenAHash(x, y int, seed int64) float64 {
	h := uint64(int64(x))*0x9E3779B97F4A7C15 ^ uint64(int64(y))*0xC2B2AE3D27D4EB4F ^ uint64(seed)
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	h *= 0x94D049BB133111EB
	h ^= h >> 29
	return float64(h>>11) / float64(uint64(1)<<53)
}

// zenANoise: smooth value noise 0…1
func zenANoise(fx, fy float64, seed int64) float64 {
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	ux, uy := fx-float64(ix), fy-float64(iy)
	ux, uy = ux*ux*(3-2*ux), uy*uy*(3-2*uy)
	a, b := zenAHash(ix, iy, seed), zenAHash(ix+1, iy, seed)
	c, d := zenAHash(ix, iy+1, seed), zenAHash(ix+1, iy+1, seed)
	return (a+(b-a)*ux)*(1-uy) + (c+(d-c)*ux)*uy
}

// zenAField: when a cell of the interface gives in to the water, 0 first … 1 last:
// wide soft patches, smaller ones inside them and a little grain
func zenAField(x, y int, seed int64) float64 {
	fx, fy := float64(x), float64(y)
	v := 0.6*zenANoise(fx/15, fy/5.5, seed) + 0.4*zenANoise(fx/5, fy/2.2, seed+7)
	v = clamp01(0.5 + (v-0.5)*2.1)
	return 0.8*v + 0.2*zenAHash(x, y, seed+13)
}

// ---------- the interface as cells ----------

type zenACell struct {
	s            string // the rune (with anything zero-width that follows it)
	w            int
	fg, bg       [3]float64
	hasFg, hasBg bool
	attr         string // every other SGR parameter, passed through
}

// zenAParse splits a finished ANSI line into cells with their colors
func zenAParse(line string) []zenACell {
	var out []zenACell
	var cur zenACell
	rs := []rune(line)
	num := func(p []string, i int) float64 {
		if i >= len(p) {
			return 0
		}
		v, _ := strconv.Atoi(p[i])
		return float64(v)
	}
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == 0x1b {
			if i+1 < len(rs) && rs[i+1] == '[' {
				j := i + 2
				for j < len(rs) && (rs[j] < 0x40 || rs[j] > 0x7e) {
					j++
				}
				if j < len(rs) && rs[j] == 'm' {
					p := strings.FieldsFunc(string(rs[i+2:j]), func(c rune) bool { return c == ';' || c == ':' })
					if len(p) == 0 {
						cur = zenACell{}
					}
					for k := 0; k < len(p); k++ {
						switch {
						case p[k] == "0" || p[k] == "00":
							cur = zenACell{}
						case (p[k] == "38" || p[k] == "48") && k+1 < len(p) && p[k+1] == "2":
							c := [3]float64{num(p, k+2), num(p, k+3), num(p, k+4)}
							if p[k] == "38" {
								cur.fg, cur.hasFg = c, true
							} else {
								cur.bg, cur.hasBg = c, true
							}
							k += 4
						case (p[k] == "38" || p[k] == "48") && k+2 < len(p) && p[k+1] == "5":
							cur.attr += ";" + p[k] + ";5;" + p[k+2]
							k += 2
						case p[k] == "39":
							cur.hasFg = false
						case p[k] == "49":
							cur.hasBg = false
						default:
							cur.attr += ";" + p[k]
						}
					}
				}
				i = j
			} else if i+1 < len(rs) {
				i++ // some other two-byte escape: drop it
			}
			continue
		}
		if r < 32 {
			continue
		}
		w := runewidth.RuneWidth(r)
		if w == 0 {
			if n := len(out); n > 0 {
				out[n-1].s += string(r)
			}
			continue
		}
		c := cur
		c.s, c.w = string(r), w
		out = append(out, c)
	}
	return out
}

// zenARow builds one line out of cells, writing a color only when it changes
type zenARow struct {
	sb   strings.Builder
	last string
}

func (r *zenARow) put(style, s string) {
	if style != r.last {
		if r.last != "" {
			r.sb.WriteString("\x1b[0m")
		}
		if style != "" {
			r.sb.WriteString("\x1b[0" + style + "m")
		}
		r.last = style
	}
	r.sb.WriteString(s)
}

func (r *zenARow) scene(c acell) {
	if c.r == ' ' && !c.hasBg {
		r.put("", " ")
		return
	}
	st := ";38;2;" + anNums(c.fg)
	if c.hasBg {
		st += ";48;2;" + anNums(c.bg)
	}
	r.put(st, string(c.r))
}

func (r *zenARow) String() string {
	if r.last != "" {
		r.sb.WriteString("\x1b[0m")
		r.last = ""
	}
	return r.sb.String()
}

// zenAWash thins a color like ink in water: it loses its hue, then its strength
func zenAWash(c [3]float64, k float64) [3]float64 {
	g := 0.3*c[0] + 0.55*c[1] + 0.15*c[2]
	pale := lerp3([3]float64{g, g, g}, mustHex(th.Dim), 0.35)
	return lerp3(animBG, lerp3(pale, c, math.Sqrt(k)), math.Pow(k, 0.85))
}

// ---------- the scene ----------

// zenAInk: the ink color; wet 1 = just laid down, 0 = dry
func zenAInk(wet float64) [3]float64 {
	dry := lerp3(mustHex(th.Dim), mustHex(th.Text), 0.72)
	return lerp3(dry, lerp3(mustHex(th.Text), white, 0.35), clamp01(wet)*0.55)
}

const (
	zenAStart = 0.64 * math.Pi  // where the brush lands: lower left
	zenASweep = 1.80 * math.Pi  // how far it travels, clockwise; the rest stays open
	zenATau   = 2 * math.Pi     // a full turn
	zenARc    = 0.83            // centre line of the stroke, in radii
	zenAGapK  = zenATau - 1e-09 // guard for the modulo
)

// zenAWidth: thickness of the stroke at s (0 start … 1 end), in sub-pixels
func zenAWidth(R, s float64, seed int64) float64 {
	ph := float64(seed%97) * 0.13
	w := R * (0.30*math.Pow(1-s, 1.5) + 0.045) * (1 + 0.10*math.Sin(s*11+ph))
	return math.Max(1.05, w)
}

// zenAEnso draws the brush circle: centre (cx, cy) and radius R in sub-pixels,
// drawn = how much of the stroke is on the paper, wet = how fresh the ink is
func zenAEnso(cv *acanvas, cx, cy, R, drawn, alpha, wet float64, seed int64) {
	if alpha <= 0.02 || drawn <= 0 || R < 1.5 {
		return
	}
	ph := float64(seed%89) * 0.21
	w0 := zenAWidth(R, 0, seed)
	sx0 := cx + R*zenARc*math.Cos(zenAStart)
	sy0 := cy + R*zenARc*math.Sin(zenAStart)
	for sy := int(cy - R - 2); sy <= int(cy+R+2); sy++ {
		for x := int(cx - R - 2); x <= int(cx+R+2); x++ {
			dx, dy := float64(x)+0.5-cx, float64(sy)+0.5-cy
			d := math.Hypot(dx, dy)
			ang := math.Mod(math.Atan2(dy, dx)-zenAStart+2*zenATau, zenATau)
			if ang > zenAGapK {
				ang = 0
			}
			s := ang / zenASweep
			cov := 0.0
			if s <= 1 {
				rc := R * (zenARc + 0.022*math.Sin(s*4.3+ph) - 0.03*s)
				wd := zenAWidth(R, s, seed)
				cov = clamp01(wd/2 - math.Abs(d-rc) + 0.5)
				// the tip of the brush is soft
				cov *= clamp01((drawn-s)*zenASweep*rc/1.6 + 0.2)
				if s > drawn {
					cov = 0
				}
				// a drying brush leaves streaks towards the end
				if wd > 2.4 && s > 0.5 {
					band := int(math.Floor(d - rc + 50))
					if zenAHash(band, int(s*26), seed+3) < smooth(0.5, 1, s)*0.7 {
						cov *= 0.4
					}
				}
			}
			// the round blob where the brush first touched the paper
			if s > 1 || s < 0.04 {
				cov = math.Max(cov, clamp01(w0/2-math.Hypot(float64(x)+0.5-sx0, float64(sy)+0.5-sy0)+0.5))
				if s > 1 {
					s = 0
				}
			}
			if cov < 0.12 {
				continue
			}
			front := clamp01(1 - (drawn-s)/0.14)
			col := zenAInk(wet*0.6 + front*wet)
			cv.px(x, sy, anFade(col, alpha*cov*(1-0.3*s)))
		}
	}
}

// zenARings: the drop has landed at (cx, cy); p = 0…1 since the impact
func zenARings(cv *acanvas, cx, cy, R, p, alpha float64) {
	if p <= 0 || alpha <= 0.02 {
		return
	}
	col := lerp3(mustHex(th.Dim), th.A, 0.3)
	maxR := R * 0.58
	type ring struct{ r, a float64 }
	var rs []ring
	for i := 0; i < 3; i++ {
		q := clamp01((p - 0.16*float64(i)) / 0.68)
		if q <= 0 || q >= 1 {
			continue
		}
		rr := maxR * (1 - math.Pow(1-q, 2.2)) * (1 - 0.18*float64(i))
		rs = append(rs, ring{rr, math.Pow(1-q, 1.1) * (0.85 - 0.15*float64(i)) * smooth(0, 0.12, q)})
	}
	blot := math.Max(0.8, R*0.085) * (0.6 + 0.4*smooth(0, 0.5, p))
	for sy := int(cy - maxR - 1); sy <= int(cy+maxR+1); sy++ {
		for x := int(cx - maxR - 1); x <= int(cx+maxR+1); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(sy)+0.5-cy)
			v := 0.0
			for _, r := range rs {
				v = math.Max(v, r.a*clamp01(1.1-math.Abs(d-r.r)))
			}
			c := anFade(col, alpha*v)
			if b := clamp01(blot - d + 0.5); b > 0.2 {
				c, v = anFade(zenAInk(1-p), alpha*b), 1
			}
			if v > 0.1 {
				cv.px(x, sy, c)
			}
		}
	}
}

// zenASoak writes a centered line that soaks into the paper from the middle
// outwards between t0 and t1; out = 1 … 0 fades the whole line away
func zenASoak(cv *acanvas, s string, y int, col [3]float64, t, t0, t1, out float64, seed int64) {
	if t <= t0 || out <= 0.02 || y < 0 || y >= cv.h {
		return
	}
	if runewidth.StringWidth(s) > cv.w-2 {
		s = trunc(s, cv.w-2)
	}
	rs := []rune(s)
	x := (cv.w - runewidth.StringWidth(s)) / 2
	mid := float64(len(rs)-1) / 2
	span := t1 - t0
	for i, r := range rs {
		d := 0.0
		if mid > 0 {
			d = math.Abs(float64(i)-mid) / mid
		}
		st := t0 + span*0.5*(0.7*d+0.3*zenAHash(i, y, seed))
		k := smooth(st, st+span*0.5, t) * out
		if r != ' ' && k > 0.04 {
			cv.set(x, y, r, anFade(col, k))
		}
		x += runewidth.RuneWidth(r)
	}
}

// zenALogo: the big BLANKCLOUD, soaking in like zenASoak
func zenALogo(cv *acanvas, x0, y0 int, t, t0, t1, out float64, seed int64) {
	if t <= t0 || out <= 0.02 {
		return
	}
	span := t1 - t0
	for _, c := range logoCells() {
		d := math.Abs(float64(c.x)-logoW/2) / (logoW / 2)
		n := zenANoise(float64(c.x)/3.5, float64(c.y)/1.5, seed+21)
		st := t0 + span*0.55*(0.6*d+0.4*n)
		k := smooth(st, st+span*0.45, t) * out
		if k <= 0.04 {
			continue
		}
		col := lerp3(mustHex(th.Text), lerp3(th.A, th.B, float64(c.x)/logoW), 0.3)
		cv.set(x0+c.x, y0+c.y, c.r, anFade(col, k))
	}
}

// zenAPetals: a few petals drifting down, swaying slowly
func zenAPetals(cv *acanvas, t, alpha float64, seed int64) {
	if alpha <= 0.02 {
		return
	}
	n := min(14, max(4, cv.w*cv.h/650))
	rng := rand.New(rand.NewSource(seed + 5))
	col := lerp3(zenAPetal, th.B, 0.2)
	SH := float64(cv.h * 2)
	for i := 0; i < n; i++ {
		x0 := (float64(i) + 0.15 + 0.7*rng.Float64()) / float64(n) * float64(cv.w)
		y0 := -0.1*SH + rng.Float64()*0.55*SH
		v := (0.45 + 0.4*rng.Float64()) * SH
		amp := 1.5 + 2.5*rng.Float64()
		ph, fr := rng.Float64()*zenATau, 3+3*rng.Float64()
		a := alpha * (0.45 + 0.35*rng.Float64())
		big := rng.Intn(3) == 0 && cv.h >= 30
		y := y0 + v*t
		x := x0 + amp*math.Sin(ph+fr*t) + 2*t
		if y < 0 || y >= SH {
			continue
		}
		a *= 1 - smooth(SH*0.8, SH, y)
		cv.px(int(x), int(y), anFade(col, a))
		if big {
			cv.px(int(x)+1, int(y)+1, anFade(col, a*0.7))
		}
	}
}

// ---------- the frame ----------

func animZen(m *model, ui string, W int) string {
	H := m.h
	a := m.anim
	if a == nil || H <= 0 {
		return ui
	}
	uiLines := strings.Split(ui, "\n")
	for len(uiLines) < H {
		uiLines = append(uiLines, "")
	}
	uiLines = uiLines[:H]
	t := a.progress()
	// the two ends are the interface itself, untouched
	if (!a.closing && t >= 0.97) || (a.closing && t <= 0) {
		return strings.Join(uiLines, "\n")
	}
	cw := max(10, W-1) // one spare column: never touch the last one
	cv := newACanvas(cw, H)
	seed := a.seed
	cx := float64(cw) / 2
	logoOK := cw >= logoW+2 && H >= 12
	sub := T("an.sub")
	if a.closing {
		sub = T("an.byeSub")
	}
	if legacyConsole {
		sub = strings.ReplaceAll(sub, "♪", "♫")
	}
	text, dim := mustHex(th.Text), mustHex(th.Dim)

	var ink float64  // how much of the interface is on the paper, 0…1
	var hold float64 // how firmly the scene keeps its own cells, 0…1
	if !a.closing {
		// layout: circle, logo, greeting, a quiet line under it
		withSub := H >= 20
		textRows := 2 // gap + greeting
		if logoOK {
			textRows += 4
		}
		if withSub {
			textRows += 2
		}
		hc := min(26, int(float64(H)*0.46))
		if H < 20 {
			hc = H - textRows - 2
		}
		hc = max(2, min(hc, (cw-4)/2))
		top := max(0, (H-hc-textRows)/2)
		R := float64(hc) - 0.5
		cy := float64(top*2 + hc)
		out := 1 - smooth(0.70, 0.93, t) // the scene sinks into the paper
		wet := 1 - smooth(0.34, 0.74, t)

		zenAEnso(cv, cx, cy, R, smooth(0, 0.31, t)*1.001, out, wet, seed)
		// the drop
		if t > 0.25 && t < 0.37 {
			q := (t - 0.25) / 0.12
			y0 := math.Min(0, cy-R*1.5)
			y := y0 + (cy-y0)*q*q
			col := anFade(zenAInk(1), smooth(0, 0.15, q))
			cv.px(int(cx), int(y), col)
			if R > 9 {
				cv.px(int(cx), int(y)-1, anFade(zenAInk(0.4), 0.7*smooth(0, 0.15, q)))
			}
		}
		if t >= 0.37 {
			zenARings(cv, cx, cy, R, clamp01((t-0.37)/0.40), out)
		}
		y := top + hc + 1
		if logoOK {
			zenALogo(cv, (cw-logoW)/2, y, t, 0.39, 0.60, out, seed)
			y += 4
		}
		zenASoak(cv, spaced(greeting(), cw-4), y, lerp3(dim, text, 0.85), t, 0.47, 0.64, out, seed+1)
		if withSub {
			zenASoak(cv, sub, y+2, dim, t, 0.54, 0.68, out, seed+2)
		}
		ink = clamp01((t - 0.64) / 0.33)
		hold = out
	} else {
		hc := max(3, min(20, int(float64(H)*0.44)))
		hc = min(hc, (cw-4)/2)
		withSub := H >= 14
		rows := hc + 2
		if withSub {
			rows += 2
		}
		top := max(0, (H-rows)/2)
		R := float64(hc) - 0.5
		cy := float64(top*2 + hc)
		out := 1 - smooth(0.74, 0.97, t)
		zenAPetals(cv, t, smooth(0.08, 0.3, t)*(1-smooth(0.82, 1, t)), seed)
		// the circle is whole, then lets go from its thin end
		zenAEnso(cv, cx, cy, R, 1.001-0.45*smooth(0.62, 1, t), smooth(0.28, 0.5, t)*out, 0, seed)
		zenASoak(cv, spaced(T("an.bye"), cw-4), top+hc+1, lerp3(dim, text, 0.85), t, 0.36, 0.56, out, seed+1)
		if withSub {
			zenASoak(cv, sub, top+hc+3, dim, t, 0.42, 0.62, out, seed+2)
		}
		ink = 1 - clamp01(t/0.46)
		hold = smooth(0.28, 0.5, t)
	}

	out := make([]string, H)
	for y := 0; y < H; y++ {
		cells := zenAParse(uiLines[y])
		row := &zenARow{}
		x := 0
		sceneAt := func(n int) {
			for i := 0; i < n; i++ {
				if x+i < cw {
					row.scene(cv.c[y*cw+x+i])
				} else {
					row.put("", " ")
				}
			}
		}
		for _, c := range cells {
			// every cell gives in at its own moment, softly
			n := zenAField(x, y, seed) * 0.68
			k := smooth(n, n+0.32, ink)
			if a.closing {
				k = 1 - smooth(n, n+0.32, 1-ink)
			}
			blank := c.s == " " && !c.hasBg && c.attr == ""
			// ink that is already on the paper is not painted over until it has faded
			// (the two cross over when both are at half strength)
			thr := 0.07
			for i := 0; i < c.w && x+i < cw; i++ {
				if sc := cv.c[y*cw+x+i]; sc.r != ' ' || sc.hasBg {
					k = math.Min(k, 1-hold)
					thr = math.Max(thr, hold)
				}
			}
			switch {
			case blank || k < thr:
				sceneAt(c.w) // paper: the scene shows through
			case k >= 0.999:
				st := c.attr
				if c.hasFg {
					st += ";38;2;" + anNums(c.fg)
				}
				if c.hasBg {
					st += ";48;2;" + anNums(c.bg)
				}
				row.put(st, c.s)
			default:
				fg := text
				if c.hasFg {
					fg = c.fg
				}
				st := c.attr + ";38;2;" + anNums(zenAWash(fg, k))
				if c.hasBg {
					st += ";48;2;" + anNums(zenAWash(c.bg, k))
				}
				s := c.s
				if k < 0.3 && !c.hasBg && c.w == 1 && s != " " {
					s = "·" // thinned out to a speck
				}
				row.put(st, s)
			}
			x += c.w
		}
		if x < cw {
			sceneAt(cw - x)
		}
		out[y] = row.String()
	}
	return strings.Join(out, "\n")
}
