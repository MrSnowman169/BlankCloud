package main

import (
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

// Greetings and farewells: three of each, picked at random, 1.5–3 s.
// Any key skips; both can be switched off in the settings (Z).
//
//	greeting 0 · synthwave sunrise — a striped sun rises over a neon grid, the logo shimmers
//	greeting 1 · starfall          — stars fly in and gather into the logo, a light sweep runs over it
//	greeting 2 · aurora            — northern lights flow, a chrome CD spins, the greeting types itself
//	farewell 0 · sunset            — the interface dims, the sun sinks behind the horizon
//	farewell 1 · stardust          — the logo breaks into stars that drift away
//	farewell 2 · aurora fade       — the CD slows down, the lights fade, the words wipe out
//
// The interface itself fades in / out softly (its colors are scaled), from the
// middle of the screen outwards — never a hard wipe.

type animState struct {
	closing bool
	variant int
	start   time.Time
	dur     time.Duration
	seed    int64
}

var openDur = []time.Duration{2800 * time.Millisecond, 2700 * time.Millisecond, 2700 * time.Millisecond}
var closeDur = []time.Duration{1700 * time.Millisecond, 1700 * time.Millisecond, 1700 * time.Millisecond}

// the window is closing (X): Windows waits ~5 s, so the farewell is shortened
const closeOnXDur = 1200 * time.Millisecond

// newAnim: the greeting or the farewell of the current interface style
func newAnim(cfg *Config, closing bool) *animState {
	a := &animState{closing: closing, variant: rand.Intn(3), seed: rand.Int63()}
	st := curStyle(cfg)
	switch {
	case st.anim != nil && closing:
		a.dur = st.outroDur
	case st.anim != nil:
		a.dur = st.introDur
	case closing:
		a.dur = closeDur[a.variant]
	default:
		a.dur = openDur[a.variant]
	}
	return a
}

func (a *animState) progress() float64 {
	if a.start.IsZero() {
		return 0
	}
	return math.Min(1, float64(time.Since(a.start))/float64(a.dur))
}

// animTick ends a finished animation (quits after the farewell)
func (m *model) animTick() tea.Cmd {
	a := m.anim
	if a == nil {
		return nil
	}
	if a.start.IsZero() {
		if m.w == 0 {
			return nil // wait for the window size
		}
		a.start = time.Now()
	}
	if a.progress() >= 1 {
		m.anim = nil
		if a.closing {
			return tea.Quit
		}
	}
	return nil
}

// quit: the farewell, or right away
func (m *model) quit() tea.Cmd {
	if m.cfg.NoOutro || m.cfg.LowPerf || curStyle(m.cfg).still || m.w == 0 {
		return tea.Quit
	}
	if m.anim != nil && m.anim.closing {
		return tea.Quit // second press: no waiting
	}
	m.karaoke, m.help, m.settings, m.input = false, false, false, inNone
	m.anim = newAnim(m.cfg, true)
	return nil
}

// ---------- closing the window (X) ----------

// closeMsg: the console window / terminal is being closed (SIGTERM / SIGHUP,
// on Windows CTRL_CLOSE_EVENT arrives as SIGTERM)
type closeMsg struct{}

// app wraps the model: it turns closeMsg into a short farewell
type app struct{ m *model }

func (a app) Init() tea.Cmd { return a.m.Init() }
func (a app) View() string  { return a.m.View() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(closeMsg); ok {
		m := a.m
		if m.cfg.NoOutro || m.cfg.LowPerf || curStyle(m.cfg).still || m.w == 0 {
			return a, tea.Quit
		}
		if m.anim == nil || !m.anim.closing {
			m.karaoke, m.help, m.settings, m.input = false, false, false, inNone
			m.anim = newAnim(m.cfg, true)
		}
		m.anim.dur = min(m.anim.dur, closeOnXDur)
		if m.anim.start.IsZero() {
			m.anim.start = time.Now()
		}
		return a, nil
	}
	_, cmd := a.m.Update(msg)
	return a, cmd
}

// ---------- drawing ----------

var animBG = [3]float64{11, 14, 20}

type acell struct {
	r     rune
	fg    [3]float64
	bg    [3]float64
	hasBg bool
}

// acanvas: a frame of cells, turned into ANSI lines at the end
type acanvas struct {
	w, h int
	c    []acell
}

func newACanvas(w, h int) *acanvas {
	cv := &acanvas{w: w, h: h, c: make([]acell, w*h)}
	for i := range cv.c {
		cv.c[i].r = ' '
	}
	return cv
}

func (cv *acanvas) set(x, y int, r rune, fg [3]float64) {
	if x < 0 || y < 0 || x >= cv.w || y >= cv.h {
		return
	}
	c := &cv.c[y*cv.w+x]
	c.r, c.fg = r, fg
}

// px sets one half-block sub-pixel (sy = 2·row or 2·row+1)
func (cv *acanvas) px(x, sy int, col [3]float64) {
	y := sy / 2
	if x < 0 || y < 0 || x >= cv.w || y >= cv.h {
		return
	}
	c := &cv.c[y*cv.w+x]
	top := sy%2 == 0
	switch {
	case c.r == '▀' && !top:
		c.bg, c.hasBg = col, true
	case c.r == '▄' && top:
		c.r, c.bg, c.hasBg, c.fg = '▀', c.fg, true, col
	case c.r == '▀' && c.hasBg && top:
		c.fg = col
	case top:
		c.r, c.fg, c.hasBg = '▀', col, false
	default:
		c.r, c.fg, c.hasBg = '▄', col, false
	}
}

func (cv *acanvas) lines() []string {
	out := make([]string, cv.h)
	for y := 0; y < cv.h; y++ {
		var sb strings.Builder
		styled := false
		for x := 0; x < cv.w; x++ {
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
		out[y] = sb.String()
	}
	return out
}

func anNums(c [3]float64) string {
	cl := func(v float64) string { return strconv.Itoa(int(math.Max(0, math.Min(255, v)))) }
	return cl(c[0]) + ";" + cl(c[1]) + ";" + cl(c[2])
}

// fade a color toward the background: k = 1 full, 0 gone
func anFade(c [3]float64, k float64) [3]float64 { return lerp3(animBG, c, clamp01(k)) }

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func smooth(a, b, v float64) float64 {
	k := clamp01((v - a) / (b - a))
	return k * k * (3 - 2*k)
}

var white = [3]float64{255, 255, 255}

// text writes s centered (or at x0 ≥ 0) with a gradient, a light sweep and a typing cursor
func (cv *acanvas) text(s string, x0, y int, a, b [3]float64, alpha, sweep float64, typed int) {
	rs := []rune(s)
	w := runewidth.StringWidth(s)
	if x0 < 0 {
		x0 = (cv.w - w) / 2
	}
	x := x0
	for i, r := range rs {
		if typed >= 0 && i >= typed {
			break
		}
		k := 0.0
		if len(rs) > 1 {
			k = float64(i) / float64(len(rs)-1)
		}
		col := lerp3(a, b, k)
		if sweep > -10 {
			col = lerp3(col, white, 0.75*math.Max(0, 1-math.Abs(float64(x)-sweep)/3))
		}
		cv.set(x, y, r, anFade(col, alpha))
		x += runewidth.RuneWidth(r)
	}
	if typed >= 0 && typed < len(rs) && time.Now().UnixMilli()/250%2 == 0 {
		cv.set(x, y, '▌', anFade(b, alpha))
	}
}

var logoWord = []rune("BLANKCLOUD")

const logoW = 40 // 10 letters × 4 cells

// logoCells: every non-empty cell of the big logo with its rune (relative coords)
func logoCells() []struct {
	x, y int
	r    rune
} {
	var out []struct {
		x, y int
		r    rune
	}
	for row := 0; row < 3; row++ {
		x := 0
		for _, l := range logoWord {
			for _, r := range "░" + bigFont[l][row] {
				if r != '░' {
					out = append(out, struct {
						x, y int
						r    rune
					}{x, row, r})
				}
				x++
			}
		}
	}
	return out
}

// logo draws the big logo with a gradient and a light sweep (sweep = screen x)
func (cv *acanvas) logo(x0, y0 int, alpha, sweep float64) {
	for _, c := range logoCells() {
		k := float64(c.x) / logoW
		col := lerp3(th.A, th.B, k)
		col = lerp3(col, white, 0.8*math.Max(0, 1-math.Abs(float64(x0+c.x)-sweep)/4))
		cv.set(x0+c.x, y0+c.y, c.r, anFade(col, alpha))
	}
}

// greeting by the time of day
func greeting() string {
	h := time.Now().Hour()
	switch {
	case h >= 5 && h < 12:
		return T("an.morning")
	case h >= 12 && h < 17:
		return T("an.day")
	case h >= 17 && h < 23:
		return T("an.evening")
	}
	return T("an.night")
}

// spaced: "д о б р ы й" — wide letters for the big line
func spaced(s string, w int) string {
	rs := []rune(strings.ToUpper(s))
	if len(rs)*2-1 > w {
		return strings.ToUpper(s)
	}
	var sb strings.Builder
	for i, r := range rs {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// ---------- scenes ----------

// sunScene: a striped synthwave sun at height rise (0 below the horizon … 1 up) over a neon grid
func (cv *acanvas) sunScene(seed int64, t, rise, alpha float64) {
	W, H := cv.w, cv.h
	hz := int(float64(H) * 0.66) // horizon row
	cx := float64(W) / 2
	R := math.Min(float64(H)*0.42, float64(W)*0.16) // radius in sub-pixels (rows·2 = cells)
	cy := float64(hz*2) + R*0.15 - rise*R*1.05      // centre in sub-pixels
	// stars in the sky only, a soft halo around the sun
	sky := newACanvas(W, hz)
	sky.stars(seed, W*hz/45, alpha*0.8)
	copy(cv.c, sky.c)
	for y := 0; y < hz; y++ {
		for x := 0; x < W; x++ {
			d := math.Hypot(float64(x)-cx, float64(y*2)+1-cy) / R
			if d > 1.05 && d < 1.9 && cv.c[y*W+x].r == ' ' {
				g := (1.9 - d) / 0.85
				r := '·'
				if g > 0.6 {
					r = '░'
				}
				if (x*7+y*13)%3 == 0 || g > 0.6 {
					cv.set(x, y, r, anFade(lerp3([3]float64{255, 90, 160}, th.B, 0.4), alpha*g*0.4))
				}
			}
		}
	}
	for sy := 0; sy < hz*2; sy++ {
		dy := float64(sy) + 0.5 - cy
		if math.Abs(dy) > R {
			continue
		}
		// stripes cut the lower half, thicker towards the horizon
		if dy > 0 {
			band := math.Mod(dy, R/3.2)
			if band < (dy/R)*(R/3.2)*0.55 {
				continue
			}
		}
		half := math.Sqrt(R*R-dy*dy) * 1.0
		// synthwave sun: warm gold on top → hot pink below, tinted by the theme
		v := clamp01((dy + R) / (2 * R))
		col := lerp3([3]float64{255, 214, 120}, [3]float64{255, 72, 160}, v)
		col = lerp3(col, lerp3(th.A, th.B, v), 0.3)
		for x := int(cx - half); x <= int(cx+half); x++ {
			cv.px(x, sy, anFade(col, alpha))
		}
	}
	// horizon
	for x := 0; x < W; x++ {
		k := 1 - math.Abs(float64(x)-cx)/cx
		cv.set(x, hz, '─', anFade(lerp3(th.C, th.B, k), alpha*(0.5+0.5*k)))
	}
	// floor: lines from the vanishing point + rows that run towards you
	fh := H - hz - 1
	for y := hz + 1; y < H; y++ {
		d := float64(y-hz) / float64(max(1, fh)) // 0 far … 1 near
		fade := alpha * (0.35 + 0.65*d)
		run := math.Mod(d*d*6-t*3, 1)
		if run < 0 {
			run++
		}
		if run < 0.22 {
			for x := 0; x < W; x++ {
				cv.set(x, y, '─', anFade(th.C, fade*0.7))
			}
		}
		for k := -8; k <= 8; k++ {
			x := int(cx + float64(k)*(2+d*float64(W)/9))
			slope := float64(k) * float64(W) / 9 / float64(max(1, fh)) // cells per row
			r := '│'
			switch {
			case slope < -0.7:
				r = '/'
			case slope > 0.7:
				r = '\\'
			}
			cv.set(x, y, r, anFade(lerp3(th.C, th.A, d), fade))
		}
	}
}

// stars: a slow field of twinkling points
func (cv *acanvas) stars(seed int64, n int, alpha float64) {
	rng := rand.New(rand.NewSource(seed))
	now := float64(time.Now().UnixMilli())
	for i := 0; i < n; i++ {
		x, y := rng.Intn(cv.w), rng.Intn(cv.h)
		tw := 0.5 + 0.5*math.Sin(now/300+float64(i)*1.7)
		r := '·'
		if i%7 == 0 {
			r = []rune(G.Star)[0]
		}
		cv.set(x, y, r, anFade(lerp3(th.C, white, tw*0.6), alpha*(0.3+0.7*tw)))
	}
}

// aurora: curtains of northern lights — a bright lower edge that waves,
// light rising from it in vertical streaks, green below and violet above
func (cv *acanvas) aurora(t, alpha float64) {
	shades := []rune(" ░▒▓█")
	green := lerp3([3]float64{70, 240, 170}, th.A, 0.35)
	violet := lerp3([3]float64{170, 110, 255}, th.B, 0.4)
	H := float64(cv.h)
	level := map[rune]int{' ': 0, '░': 1, '▒': 2, '▓': 3, '█': 4}
	for x := 0; x < cv.w; x++ {
		fx := float64(x)
		for c := 0; c < 2; c++ {
			fc := float64(c)
			base := H*(0.42+0.16*fc) + 2.4*math.Sin(fx*0.045+t*0.9+fc*2) + 1.3*math.Sin(fx*0.13-t*1.7+fc)
			L := H * (0.22 + 0.1*math.Sin(fx*0.07+t*1.1+fc*3)) * (1 - 0.35*fc)
			streak := 0.45 + 0.55*math.Pow(0.5+0.5*math.Sin(fx*0.85+2.2*math.Sin(fx*0.21+t*1.8+fc)), 1.5)
			for y := int(base - L); y <= int(base)+1; y++ {
				if y < 0 || y >= cv.h {
					continue
				}
				u := clamp01((float64(y) - (base - L)) / L) // 0 top … 1 lower edge
				v := math.Pow(u, 1.6) * streak * alpha
				if float64(y) > base {
					v *= 0.35 // a glow just under the edge
				}
				idx := min(4, int(v*4.4))
				if idx <= 0 || level[cv.c[y*cv.w+x].r] >= idx {
					continue // the brighter curtain wins
				}
				col := lerp3(violet, green, u)
				cv.set(x, y, shades[idx], anFade(lerp3(col, white, 0.2*v), 0.3+0.7*v))
			}
		}
	}
}

// textX: where cv.text puts a line of width tw (x0 < 0 = centered)
func textX(x0, cw, tw int) int {
	if x0 < 0 {
		return (cw - tw) / 2
	}
	return x0
}

// calm: clears a box behind text so it reads over a busy scene
func (cv *acanvas) calm(x0, y0, w, h int) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			if x >= 0 && y >= 0 && x < cv.w && y < cv.h {
				cv.c[y*cv.w+x] = acell{r: ' '}
			}
		}
	}
}

// disc: an iridescent chrome CD spinning at angle, radius R sub-pixels
func (cv *acanvas) disc(cx, cy, R, angle, alpha float64) {
	for sy := int(cy - R); sy <= int(cy+R); sy++ {
		for x := int(cx - R); x <= int(cx+R); x++ {
			dx, dy := float64(x)+0.5-cx, float64(sy)+0.5-cy
			r := math.Hypot(dx, dy) / R
			if r > 1 || r < 0.14 {
				continue
			}
			var col [3]float64
			switch {
			case r < 0.32:
				col = [3]float64{205, 214, 228}
			case r > 0.95:
				col = [3]float64{150, 160, 180}
			default:
				a := math.Atan2(dy, dx) - angle
				hue := math.Mod(a/math.Pi+r*0.9+4, 1)
				cr, cg, cb := hsv(hue, 0.45, 0.75+0.25*math.Abs(math.Cos(a*2)))
				col = lerp3([3]float64{float64(cr), float64(cg), float64(cb)}, th.A, 0.25)
			}
			cv.px(x, sy, anFade(col, alpha))
		}
	}
}

// ---------- the frame ----------

var sgrColor = regexp.MustCompile(`([34]8);2;(\d+);(\d+);(\d+)`)

// fadeANSI scales every true color of an interface line toward the background
func fadeANSI(s string, k float64) string {
	if k >= 0.999 {
		return s
	}
	k = clamp01(k)
	return sgrColor.ReplaceAllStringFunc(s, func(m string) string {
		p := sgrColor.FindStringSubmatch(m)
		var c [3]float64
		for i := 0; i < 3; i++ {
			v, _ := strconv.Atoi(p[2+i])
			c[i] = float64(v)
		}
		return p[1] + ";2;" + anNums(lerp3(animBG, c, k))
	})
}

// viewAnim draws the frame; ui = the interface underneath (shown while it fades in / out)
func (m *model) viewAnim(ui string, W int) string {
	a := m.anim
	t := a.progress()
	H := m.h
	cw := max(10, W-1) // one spare column: never touch the last one
	uiLines := strings.Split(ui, "\n")
	for len(uiLines) < H {
		uiLines = append(uiLines, "")
	}
	cv := newACanvas(cw, H)
	elapsed := t * a.dur.Seconds()
	reveal := -1.0 // ≥ 0: the interface shows, rows from the middle outwards
	hide := -1.0   // ≥ 0: the interface fades out
	mid := float64(H-1) / 2
	logoX := (cw - logoW) / 2
	logoOK := cw >= logoW+2
	big := spaced(greeting(), cw-4)

	if !a.closing {
		switch a.variant {
		case 0: // synthwave sunrise
			al := smooth(0, 0.2, t) * (1 - smooth(0.78, 1, t))
			cv.sunScene(a.seed, elapsed, smooth(0.05, 0.55, t), al)
			ty := max(0, int(float64(H)*0.66)-int(math.Min(float64(H)*0.42, float64(cw)*0.16))-5)
			ta := smooth(0.3, 0.5, t) * (1 - smooth(0.8, 1, t))
			sw := -10 + smooth(0.45, 0.8, t)*float64(cw+20)
			if logoOK {
				cv.logo(logoX, ty, ta, sw)
				cv.text(big, -1, ty+4, th.B, th.A, ta, sw, -1)
			} else {
				cv.text(big, -1, ty+1, th.B, th.A, ta, sw, -1)
			}
			reveal = smooth(0.7, 1, t)
		case 1: // starfall into the logo
			al := 1 - smooth(0.8, 1, t)
			cv.stars(a.seed, cw*H/30, smooth(0, 0.2, t)*al)
			ly := max(0, H/2-3)
			rng := rand.New(rand.NewSource(a.seed))
			for i, c := range logoCells() {
				sx := float64(rng.Intn(cw))
				sy := float64(rng.Intn(H*3) - H)
				delay := float64(i%23) / 23 * 0.25
				k := smooth(0.05+delay, 0.4+delay, t)
				tx, ty := float64(logoX+c.x), float64(ly+c.y)
				if !logoOK {
					tx = float64(cw/2) + (tx-float64(cw/2))*0.6
				}
				x, y := sx+(tx-sx)*k, sy+(ty-sy)*k
				col := lerp3(th.A, th.B, float64(c.x)/logoW)
				sw := -10 + smooth(0.62, 0.85, t)*float64(cw+20)
				col = lerp3(col, white, 0.8*math.Max(0, 1-math.Abs(x-sw)/4))
				r := c.r
				if k < 0.98 { // still flying: a spark
					r = '·'
					if k > 0.6 {
						r = []rune(G.Star)[0]
					}
					col = lerp3(white, col, k)
				}
				cv.set(int(x+0.5), int(y+0.5), r, anFade(col, al))
			}
			ta := smooth(0.55, 0.7, t) * al
			cv.text(big, -1, ly+5, th.B, th.A, ta, -10+smooth(0.65, 0.9, t)*float64(cw+20), int(smooth(0.5, 0.72, t)*float64(len([]rune(big)))))
			cv.text(T("an.sub"), -1, ly+7, mustHex(th.Dim), th.C, smooth(0.65, 0.78, t)*al, -100, -1)
			reveal = smooth(0.72, 1, t)
		default: // aurora + CD + typed greeting
			al := smooth(0, 0.25, t) * (1 - smooth(0.78, 1, t))
			cv.aurora(elapsed, al)
			R := math.Min(float64(H)*0.55, 9)
			tw := runewidth.StringWidth(big)
			cx := float64(cw)/2 - float64(tw)/2 - R - 3
			ty := H/2 - 1
			x0 := -1
			if cx-R > 1 {
				x0 = int(cx + R + 3)
				cv.disc(cx, float64(ty*2)+1, R, elapsed*(5-3*t), al)
			}
			n := int(smooth(0.25, 0.6, t) * float64(len([]rune(big))+1))
			cv.calm(textX(x0, cw, tw)-2, ty-1, tw+5, 5)
			cv.text(big, x0, ty, th.A, th.B, al, -10+smooth(0.6, 0.8, t)*float64(cw+20), min(n, len([]rune(big))))
			sub := T("an.sub")
			if x0 >= 0 {
				x0 += (tw - runewidth.StringWidth(sub)) / 2
			}
			cv.text(sub, x0, ty+2, mustHex(th.Dim), th.C, smooth(0.55, 0.68, t)*al, -100, -1)
			reveal = smooth(0.7, 1, t)
		}
	} else {
		bye := spaced(T("an.bye"), cw-4)
		switch a.variant {
		case 0: // sunset
			hide = 1 - smooth(0, 0.3, t)
			al := smooth(0.22, 0.4, t) * (1 - smooth(0.82, 1, t))
			cv.sunScene(a.seed, elapsed, 1-smooth(0.3, 0.9, t), al)
			cv.text(bye, -1, max(0, int(float64(H)*0.2)), th.B, th.A, smooth(0.3, 0.45, t)*(1-smooth(0.8, 1, t)), -10+smooth(0.35, 0.7, t)*float64(cw+20), -1)
		case 1: // stardust
			hide = 1 - smooth(0, 0.3, t)
			al := 1 - smooth(0.85, 1, t)
			ly := max(0, H/2-3)
			rng := rand.New(rand.NewSource(a.seed))
			for _, c := range logoCells() {
				ang := rng.Float64() * 2 * math.Pi
				sp := 6 + rng.Float64()*float64(cw)/3
				k := smooth(0.45, 1, t) * (0.6 + 0.4*rng.Float64())
				tx, ty := float64(logoX+c.x), float64(ly+c.y)
				if !logoOK {
					tx = float64(cw/2) + (tx-float64(cw/2))*0.6
				}
				x, y := tx+math.Cos(ang)*sp*k, ty+math.Sin(ang)*sp*k*0.5
				col := lerp3(th.A, th.B, float64(c.x)/logoW)
				r := c.r
				if k > 0.02 {
					r = '·'
					if k < 0.4 {
						r = []rune(G.Star)[0]
					}
				}
				cv.set(int(x+0.5), int(y+0.5), r, anFade(col, smooth(0.2, 0.35, t)*al*(1-k*0.7)))
			}
			cv.text(bye, -1, ly+5, th.B, th.A, smooth(0.3, 0.45, t)*(1-smooth(0.75, 0.95, t)), -100, -1)
			cv.text(T("an.byeSub"), -1, ly+7, mustHex(th.Dim), th.C, smooth(0.35, 0.5, t)*(1-smooth(0.7, 0.9, t)), -100, -1)
		default: // aurora fade
			hide = 1 - smooth(0, 0.3, t)
			al := smooth(0.2, 0.4, t) * (1 - smooth(0.75, 1, t))
			cv.aurora(elapsed, al)
			R := math.Min(float64(H)*0.55, 9)
			tw := runewidth.StringWidth(bye)
			cx := float64(cw)/2 - float64(tw)/2 - R - 3
			ty := H/2 - 1
			x0 := -1
			if cx-R > 1 {
				x0 = int(cx + R + 3)
				cv.disc(cx, float64(ty*2)+1, R, 4*elapsed*(1-0.6*t), al)
			}
			n := len([]rune(bye)) - int(smooth(0.6, 0.9, t)*float64(len([]rune(bye))))
			cv.calm(textX(x0, cw, tw)-2, ty-1, tw+5, 3)
			cv.text(bye, x0, ty, th.A, th.B, smooth(0.25, 0.4, t), -100, n)
		}
	}

	scene := cv.lines()
	out := make([]string, H)
	for y := 0; y < H; y++ {
		switch {
		case reveal >= 0:
			// rows open from the middle outwards, each one fading in
			d := math.Abs(float64(y)-mid) / math.Max(1, mid)
			k := clamp01(reveal*1.6 - d*0.6)
			if k > 0 {
				out[y] = fadeANSI(uiLines[y], k)
			} else {
				out[y] = scene[y]
			}
		case hide > 0:
			d := math.Abs(float64(y)-mid) / math.Max(1, mid)
			k := clamp01(hide*1.4 - d*0.4)
			if k > 0 {
				out[y] = fadeANSI(uiLines[y], k)
			} else {
				out[y] = scene[y]
			}
		default:
			out[y] = scene[y]
		}
	}
	return strings.Join(out, "\n")
}
