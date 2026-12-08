package main

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	tea "github.com/charmbracelet/bubbletea"
)

// Beat-driven equalizer: mpv measures the loudness of what is playing
// (astats, ~15 polls a second); the bars follow it, kick on every onset
// and fall back slowly, like a real spectrum display. The classic mode
// (settings) keeps the old decorative animation.

const eqBars = 16

type beatState struct {
	lvl, avg float64         // current loudness 0…1 and its slow average
	kick     float64         // decaying impulse of the last onset
	at       time.Time       // last level received
	smooth   [eqBars]float64 // the bands, smoothed for the Pulsar's flowing outline
	ripples  []orbRipple     // rings of light running out of the Pulsar on beats
}

// onLevel turns RMS / peak dB into a level and detects onsets
func (m *model) onLevel(e evLevel) {
	l := math.Max(0, math.Min(1, (e.RMS+46)/40))
	if l > m.bt.avg+0.07 && l > 0.25 {
		m.bt.kick = math.Min(1, m.bt.kick+(l-m.bt.avg)*2.2)
		m.bt.addRipple(time.Now(), 0.5+(l-m.bt.avg)*3)
	}
	m.bt.avg += (l - m.bt.avg) * 0.12
	m.bt.lvl = l
	m.bt.at = time.Now()
}

// equalizer modes (settings): classic decorative bars, live bars, the round "Pulsar"
const (
	eqClassic = "classic"
	eqBarsM   = "bars"
	eqOrb     = "orb"
)

// two modes since v2.13: the standard one (what the interface style draws by itself —
// bars, an LED matrix, a spectrum …) and the Pulsar, drawn the way each style sees it
var eqModes = []string{eqBarsM, eqOrb}

func eqMode(cfg *Config) string {
	switch cfg.EQMode {
	case eqBarsM, eqOrb:
		return cfg.EQMode
	case eqClassic: // the old decorative bars are gone: the standard ones took their place
		return eqBarsM
	}
	if cfg.EQClassic { // config from v0.6 betas
		return eqBarsM
	}
	if curStyle(cfg).id != "" && curStyle(cfg).id != "legacy" { // never chosen: every style keeps what it showed
		return eqBarsM
	}
	return eqOrb
}

// orbSkin: how a style sees the Pulsar — its colors and how much of it is drawn
type orbSkin struct {
	a, b, c, bg [3]float64
	quant       int     // > 0: brightness in that many steps (an LED look)
	noSparks    bool    // nothing circles it
	hollow      bool    // a ring only: no body, no core
	thin        float64 // width of the rim, 0 = the usual one
}

// orbSk is the skin of the next viewOrb call (nil = the theme's own colors)
var orbSk *orbSkin

// viewOrbSkin draws the Pulsar in the colors and the manner of a style
func (m *model) viewOrbSkin(w, h int, sk *orbSkin) []string {
	orbSk = sk
	defer func() { orbSk = nil }()
	return m.viewOrb(w, h)
}

func stepEQMode(cur string, d int) string {
	for i, v := range eqModes {
		if v == cur {
			return eqModes[((i+d)%len(eqModes)+len(eqModes))%len(eqModes)]
		}
	}
	return eqOrb
}

// liveEQ: the visualizer follows the real loudness (bars or Pulsar)
func (m *model) liveEQ() bool { return eqMode(m.cfg) != eqClassic }

// eqTick moves the bars toward their goals; also asks mpv for the next level
func (m *model) eqTick(now time.Time) {
	if lowPerfOn {
		return // the visualizer stays where it is
	}
	active := m.playing && !m.paused && !m.buffering
	live := m.liveEQ() && active && time.Since(m.bt.at) < 600*time.Millisecond
	if m.liveEQ() && active && m.player != nil {
		m.player.PollLevel()
	}
	ms := float64(now.UnixMilli())
	for i := range m.eq {
		goal := 0.0
		switch {
		case live:
			// low bars take the kick (bass), high bars shimmer with the level
			f := float64(i) / float64(len(m.eq)-1)
			shape := 0.55 + 0.45*math.Sin(ms/(210+float64(i)*41)+float64(i)*1.9)
			goal = m.bt.lvl*(0.35+0.55*shape) + m.bt.kick*(0.75-0.5*f)*(0.7+0.3*rand.Float64())
			goal = math.Min(1, goal)
		case active:
			goal = 0.25 + 0.75*math.Abs(math.Sin(ms/(180+float64(i)*37)+float64(i)*1.7))*rand.Float64()
		}
		if live && goal > m.eq[i] {
			m.eq[i] = goal // instant attack
		} else if live {
			m.eq[i] = math.Max(goal, m.eq[i]-0.07) // slow fall
		} else {
			m.eq[i] += (goal - m.eq[i]) * 0.45
		}
	}
	m.bt.kick *= 0.72
	for i := range m.bt.smooth { // the Pulsar flows instead of jumping
		m.bt.smooth[i] += (m.eq[i] - m.bt.smooth[i]) * 0.3
	}
}

// viewEQ: classic = one row of 12 bars; live = two rows of up to 16 bars (fits w cells)
func (m *model) viewEQ(w int) (top, bottom string) {
	if !m.liveEQ() {
		var sb strings.Builder
		for i, v := range m.eq[:12] {
			c := G.EQ[min(len(G.EQ)-1, int(v*float64(len(G.EQ))))]
			col := lerp3(th.C, th.A, float64(i)/11)
			sb.WriteString(grad(string(c), col, col) + " ")
		}
		return "", sb.String()
	}
	n := min(eqBars, max(4, (w+1)/2))
	var t, b strings.Builder
	lv := len(G.EQ) - 1 // levels per row (glyph 0 = empty)
	for i := 0; i < n; i++ {
		v := m.eq[i*len(m.eq)/n]
		steps := int(v*float64(2*lv) + 0.5)
		lo, hi := min(lv, steps), max(0, steps-lv)
		k := float64(i) / float64(max(1, n-1))
		cLo := lerp3(th.C, th.A, k)
		cHi := lerp3(th.A, th.B, k)
		b.WriteString(grad(string(G.EQ[lo]), cLo, cLo) + " ")
		t.WriteString(grad(string(G.EQ[hi]), cHi, cHi) + " ")
	}
	return t.String(), b.String()
}

// onMedia: media keys of the keyboard / headset / Windows media overlay
func (m *model) onMedia(e evMedia) (tea.Model, tea.Cmd) {
	switch e {
	case "next":
		return m.doAction("next")
	case "prev":
		return m.doAction("prev")
	case "toggle":
		return m.doAction("play")
	case "play":
		if m.paused || !m.playing {
			return m.doAction("play")
		}
	case "pause":
		if m.playing && !m.paused && m.player != nil {
			m.player.TogglePause()
		}
	case "stop":
		if m.player != nil && m.playing {
			m.player.Stop()
			m.playing = false
		}
	}
	return m, nil
}

// onSkip: ⏭ / ⏮ of the system media overlay. mpv has already left the track, so
// "previous" can't seek back inside it: late in a track it starts the track again.
func (m *model) onSkip(d int) (tea.Model, tea.Cmd) {
	if len(m.queue) == 0 || m.qIdx >= len(m.queue) {
		return m, nil
	}
	if d > 0 {
		return m.doAction("next")
	}
	if m.pos > 4 {
		return m, m.start()
	}
	return m, m.prev()
}

// ---------- Pulsar: the round visualizer ----------

// orbClock is the time source of the Pulsar's motion (tests pin it)
var orbClock = time.Now

// orbRipple: a ring of light that runs outward from the Pulsar on a beat
type orbRipple struct {
	born     time.Time
	strength float64
}

// addRipple starts a new ripple (kept to the last few)
func (b *beatState) addRipple(at time.Time, s float64) {
	if len(b.ripples) > 0 && at.Sub(b.ripples[len(b.ripples)-1].born) < 140*time.Millisecond {
		return // one ripple per beat
	}
	b.ripples = append(b.ripples, orbRipple{at, math.Min(1, s)})
	if len(b.ripples) > 4 {
		b.ripples = b.ripples[len(b.ripples)-4:]
	}
}

// orbColor: the color flowing around the ring, u wraps around 0…1 (C → A → B → C)
func orbColor(u float64) [3]float64 {
	a, b, c := th.A, th.B, th.C
	if orbSk != nil {
		a, b, c = orbSk.a, orbSk.b, orbSk.c
	}
	u = u - math.Floor(u)
	switch {
	case u < 1.0/3:
		return lerp3(c, a, smooth01(u*3))
	case u < 2.0/3:
		return lerp3(a, b, smooth01(u*3-1))
	}
	return lerp3(b, c, smooth01(u*3-2))
}

func smooth01(k float64) float64 { return k * k * (3 - 2*k) }

// viewOrb draws the Pulsar on a canvas of w cells × h rows (2h sub-pixels high):
// a soft living blob whose outline flows with the frequency bands and a few slow
// waves, a glowing rim with colors drifting around it, a core that flares on
// beats, light ripples running outward on every kick and small sparks circling
// it on a tilted orbit. Paused / stopped it rests as a dim, slowly breathing ring.
func (m *model) viewOrb(w, h int) []string {
	active := m.playing && !m.paused && !m.buffering && m.liveEQ()
	sk := orbSk
	if sk == nil {
		sk = &orbSkin{a: th.A, b: th.B, c: th.C, bg: [3]float64{11, 14, 20}}
	}
	rimW := 0.55
	if sk.thin > 0 {
		rimW = sk.thin
	}
	now := orbClock()
	t := float64(now.UnixMilli()%3600000) / 1000
	ph := float64(h * 2)
	cx, cy := float64(w)/2, ph/2
	maxR := cy - 0.7
	lvl, kick := m.bt.lvl, m.bt.kick

	// radius of the outline for every angle: smooth bands + slow harmonics
	r0 := maxR * (0.58 + 0.05*math.Sin(t*1.3))
	amp := 0.0
	if active {
		r0 = maxR * (0.5 + 0.12*lvl + 0.14*kick)
		amp = maxR * 0.3
	}
	const ctrl = 8 // control points around the circle, mirrored left / right
	var cp [ctrl]float64
	n := len(m.bt.smooth)
	for i := range cp {
		// top = bass … bottom = highs, both sides the same
		f := float64(i) / float64(ctrl-1)
		cp[i] = m.bt.smooth[min(n-1, int(f*float64(n-1)*0.8))]
	}
	radius := func(a float64) float64 {
		// a: 0 = up, clockwise; mirror to 0…π, then cosine-interpolate the control points
		x := math.Mod(a+2*math.Pi, 2*math.Pi)
		if x > math.Pi {
			x = 2*math.Pi - x
		}
		p := x / math.Pi * float64(ctrl-1)
		i := int(p)
		j := min(ctrl-1, i+1)
		k := (1 - math.Cos((p-float64(i))*math.Pi)) / 2
		band := cp[i]*(1-k) + cp[j]*k
		wob := 0.07*math.Sin(3*a+t*1.7) + 0.05*math.Sin(5*a-t*1.1) + 0.04*math.Sin(2*a+t*0.6)
		r := r0*(1+wob*(0.5+lvl)) + amp*band
		if !active {
			r = r0 * (1 + 0.03*math.Sin(3*a+t*0.8))
		}
		return math.Min(maxR, r)
	}
	bg := sk.bg
	core := lerp3(sk.b, [3]float64{255, 255, 255}, 0.35)
	pix := func(x, y int) ([3]float64, float64) {
		dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
		r := math.Hypot(dx, dy)
		a := math.Atan2(dx, -dy) // 0 = up
		R := radius(a)
		d := r - R
		var col [3]float64
		k := 0.0
		add := func(c [3]float64, v float64) {
			if v <= 0 {
				return
			}
			col = [3]float64{col[0] + c[0]*v, col[1] + c[1]*v, col[2] + c[2]*v}
			k += v
		}
		rim := orbColor(a/(2*math.Pi) + t*0.07)
		if active {
			add(rim, math.Exp(-d*d/rimW)*1.05) // the rim
			if d < 0 {                         // body: dark center, lit towards the rim
				if !sk.hollow {
					add(lerp3(sk.c, rim, 0.5), 0.12+0.45*math.Pow(r/R, 2.2))
				}
			} else {
				add(rim, 0.35*math.Exp(-d/1.1)) // outer glow
			}
			if !sk.hollow {
				add(core, (0.2*lvl+0.75*kick)*math.Exp(-r*r/(R*R*0.12))) // the core flares on a beat
			}
			for _, rp := range m.bt.ripples {
				age := now.Sub(rp.born).Seconds()
				if age < 0 || age > 0.55 {
					continue
				}
				rr := R + (cy+0.6-R)*age/0.55 // runs out to the edge of the canvas and fades there
				fade := rp.strength * (1 - age/0.55)
				add(lerp3(rim, [3]float64{255, 255, 255}, 0.3), fade*math.Exp(-(r-rr)*(r-rr)/0.5))
			}
		} else {
			breath := 0.35 + 0.15*math.Sin(t*1.6)
			add(lerp3(sk.c, rim, 0.3), math.Exp(-d*d/0.5)*breath)
			if d < 0 && !sk.hollow {
				add(sk.c, 0.08)
			}
		}
		// sparks on a tilted orbit (in front of the body only)
		ns := 3
		if active {
			ns = 5
		}
		if sk.noSparks {
			ns = 0
		}
		ax, by := math.Min(cx-0.8, maxR*1.75), maxR*0.42
		for i := 0; i < ns; i++ {
			sp := 0.45 + 0.17*float64(i)
			if active {
				sp *= 1.4 + 0.8*kick
			}
			ang := t*sp + float64(i)*2*math.Pi/float64(ns)
			px, py := ax*math.Cos(ang), by*math.Sin(ang)
			px, py = px*0.97-py*0.26, px*0.26+py*0.97 // tilt
			if math.Sin(ang) < 0 && math.Hypot(px, py) < R+0.5 {
				continue // behind the blob
			}
			dd := (dx-px)*(dx-px) + (dy-py)*(dy-py)
			tw := 0.55 + 0.45*math.Sin(t*5+float64(i)*1.7)
			v := 1.2 * tw * math.Exp(-dd/0.5)
			if !active {
				v *= 0.45
			}
			add(lerp3(sk.a, [3]float64{255, 255, 255}, 0.5), v)
		}
		if k < 0.05 {
			return bg, 0
		}
		// colors were summed weighted: average hue, keep brightness = k
		c := [3]float64{col[0] / k, col[1] / k, col[2] / k}
		if sk.quant > 0 { // an LED cannot glow halfway: a few fixed steps of brightness
			q := math.Ceil(math.Min(1, k)*float64(sk.quant)) / float64(sk.quant)
			if q < 2/float64(sk.quant) && k < 0.22 {
				return bg, 0
			}
			return lerp3(bg, c, q), k
		}
		return lerp3(bg, c, math.Min(1, k)), k
	}
	out := make([]string, h)
	for row := 0; row < h; row++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			ct, kt := pix(x, row*2)
			cb, kb := pix(x, row*2+1)
			switch {
			case kt == 0 && kb == 0:
				sb.WriteByte(' ')
				continue
			case kb == 0:
				sb.WriteString(orbFg(ct) + "▀")
			case kt == 0:
				sb.WriteString(orbFg(cb) + "▄")
			default:
				sb.WriteString(orbFg(ct) + "\x1b[48;2;" + rgbNums(cb) + "m▀")
			}
			sb.WriteString("\x1b[0m")
		}
		out[row] = sb.String()
	}
	return out
}

func rgbNums(c [3]float64) string {
	return strconv.Itoa(int(clamp(c[0]))) + ";" + strconv.Itoa(int(clamp(c[1]))) + ";" + strconv.Itoa(int(clamp(c[2])))
}

func orbFg(c [3]float64) string { return "\x1b[38;2;" + rgbNums(c) + "m" }

// orbMinIW: narrower NOW PLAYING panels keep the bars (the Pulsar needs 12 free cells)
const orbMinIW = 38

// placeOrb draws the Pulsar to the right of the state / buttons / volume rows.
// rows = spacer, state, 2 button rows, volume, queue info. The rows keep their
// own text, so the click zones of the buttons stay where they are.
func (m *model) placeOrb(rows []string, iw int) {
	used := 0
	for _, r := range rows[1:min(5, len(rows))] {
		used = max(used, lipgloss.Width(r))
	}
	h := len(rows)
	w := min(26, iw-used-2) // a canvas wider than the circle: room for the orbiting sparks
	if w < 12 {
		return
	}
	orb := m.viewOrb(w, h)
	ox := used + max(1, (iw-used-w)/2)
	for k, o := range orb {
		if lipgloss.Width(rows[k]) > ox-1 { // the queue info line gives way
			rows[k] = trunc2(rows[k], ox-1)
		}
		rows[k] += strings.Repeat(" ", max(0, ox-lipgloss.Width(rows[k]))) + o
	}
}

// orbCell: one cell of a drawn Pulsar — its glyph and the colors in front of it
type orbCell struct {
	r   rune
	sgr string
}

// orbParse splits a row of viewOrb into cells, for canvases that keep glyph and color apart
func orbParse(line string) []orbCell {
	var out []orbCell
	sgr := ""
	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			j := strings.IndexByte(line[i:], 'm')
			if j < 0 {
				break
			}
			if seq := line[i : i+j+1]; seq == "\x1b[0m" {
				sgr = ""
			} else {
				sgr += seq
			}
			i += j + 1
			continue
		}
		r, n := utf8.DecodeRuneInString(line[i:])
		out = append(out, orbCell{r, sgr})
		i += n
	}
	return out
}
