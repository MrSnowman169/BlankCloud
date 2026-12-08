package main

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

// Greeting and farewell of the "retro" style (tape deck & CRT).
//
//	greeting · the tube switches on: a dot stretches into a bright line, the line opens
//	           into the picture with a phosphor flash, a BIOS-like self-test types out
//	           (memory count, tape deck, audio), LOAD "BLANKCLOUD" starts the tape and the
//	           border fills with loading stripes, the logo and the greeting come up, then
//	           the interface is read from the tape row by row, top to bottom.
//	farewell · the interface dims, a "tape stopped" strip opens across the middle, then
//	           the picture collapses into a bright line, the line into a dot, the dot fades.
const (
	retroIntroDur = 3200 * time.Millisecond
	retroOutroDur = 2000 * time.Millisecond
)

// the two fixed colors of the style: amber phosphor and the white-hot beam
var (
	retroAnimAmber = [3]float64{255, 182, 66}
	retroAnimBeam  = [3]float64{236, 255, 244}
)

func init() {
	for k, v := range retroAnimTr {
		tr[k] = v
	}
}

var retroAnimTr = map[string][3]string{
	"retro.an.stopped": {"лента остановлена", "стрічку зупинено", "tape stopped"},
}

// greeting timeline (t = 0…1)
const (
	retroAOpen0  = 0.07 // the line starts to open
	retroAOpen1  = 0.16 // the picture is full height
	retroAPilot  = 0.37 // LOAD is typed: pilot tone stripes
	retroAData   = 0.47 // data stripes
	retroALoad0  = 0.62 // the interface starts loading
	retroALoad1  = 0.94 // the last row is loaded
	retroASettle = 0.96 // from here the frame is exactly the interface
)

func animRetro(m *model, ui string, W int) string {
	a := m.anim
	t := a.progress()
	H := m.h
	cw := max(10, W-1) // the last column is never touched
	if H <= 0 {
		return ui
	}
	uiLines := strings.Split(ui, "\n")
	for len(uiLines) < H {
		uiLines = append(uiLines, "")
	}
	uiLines = uiLines[:H]
	var out []string
	if a.closing {
		out = retroAnimOutro(a, uiLines, cw, H, t)
	} else {
		out = retroAnimIntro(a, uiLines, cw, H, t)
	}
	return strings.Join(out, "\n")
}

// ---------- greeting ----------

func retroAnimIntro(a *animState, uiLines []string, cw, H int, t float64) []string {
	if t >= retroASettle {
		return uiLines
	}
	el := t * a.dur.Seconds()
	cv := newACanvas(cw, H)
	mid := float64(H-1) / 2
	out := make([]string, H)

	// 1. the beam: a dot that stretches into a line
	if t < retroAOpen0 {
		hw := smooth(0.005, retroAOpen0-0.01, t) * float64(cw) / 2
		retroAnimLine(cv, int(mid+0.5), hw, 1)
		for y := range out {
			out[y] = retroAnimRow(cv, y, 0)
		}
		return out
	}

	// 2. the picture: border stripes + the self-test
	retroAnimScreen(cv, a.seed, t, el)
	retroAnimTube(cv, el)

	// the line opens into the picture, white-hot at first
	open := smooth(retroAOpen0, retroAOpen1, t)
	if open < 1 || t < 0.3 {
		hh := 0.5 + open*(mid+0.5)
		flash := 1 - smooth(retroAOpen0+0.01, 0.27, t)
		for y := 0; y < H; y++ {
			d := math.Abs(float64(y) - mid)
			for x := 0; x < cw; x++ {
				c := &cv.c[y*cw+x]
				if d > hh {
					*c = acell{r: ' '}
					continue
				}
				// the edge of the opening picture burns brighter
				f := clamp01(flash + 0.6*(1-open)*clamp01(1-(hh-d)/2))
				// while the tube is white-hot the picture is not readable yet
				if (c.r == ' ' && !c.hasBg) || f > 0.6 {
					if f > 0.06 {
						r := '░'
						if f > 0.45 {
							r = '▒'
						}
						if f > 0.8 {
							r = '▓'
						}
						k := 0.2 + 0.55*f
						if y%2 == 1 {
							k *= 0.72
						}
						*c = acell{r: r, fg: anFade(lerp3(th.A, retroAnimBeam, f*f), k)}
					}
					continue
				}
				c.fg = lerp3(c.fg, retroAnimBeam, f)
				if c.hasBg {
					c.bg = lerp3(c.bg, retroAnimBeam, f)
				}
			}
		}
	}

	// 3. the interface loads from the tape: whole rows on top, one row being written
	p := clamp01((t - retroALoad0) / (retroALoad1 - retroALoad0))
	pos := p * float64(H)
	full := int(pos)
	settle := 1 - smooth(retroALoad1-0.03, retroASettle-0.005, t) // scanlines and glow leave
	for y := 0; y < H; y++ {
		switch {
		case t < retroALoad0 || y > full:
			out[y] = retroAnimRow(cv, y, 0)
		case y < full:
			s := uiLines[y]
			// a freshly written row is still hot, older rows keep the scanlines
			hot := clamp01(1-float64(full-y)/3) * 0.4 * settle
			s = retroAnimTint(s, retroAnimBeam, hot)
			if y%2 == 1 {
				s = fadeANSI(s, 1-0.24*settle)
			}
			out[y] = s
		default:
			n := int((pos - float64(full)) * float64(cw+1))
			n = max(0, min(cw-1, n))
			s := retroAnimTint(pad(uiLines[y], n), retroAnimBeam, 0.45)
			out[y] = s + "\x1b[0;38;2;" + anNums(retroAnimAmber) + "m█\x1b[0m" + retroAnimRow(cv, y, n+1)
		}
	}
	return out
}

// retroAnimScreen draws the tube picture of the greeting: the border and the self-test
func retroAnimScreen(cv *acanvas, seed int64, t, el float64) {
	cw, H := cv.w, cv.h
	bw := max(2, min(10, cw/24))
	bh := max(1, min(5, H/10))
	if H < 10 {
		bh = 0
		if H >= 7 {
			bh = 1
		}
	}

	// border: plain, then pilot tone, then data
	for sy := 0; sy < H*2; sy++ {
		y := sy / 2
		col := retroAnimStripe(sy, seed, t, el)
		edge := y < bh || y >= H-bh
		for x := 0; x < cw; x++ {
			if edge || x < bw || x >= cw-bw {
				cv.px(x, sy, col)
			}
		}
	}

	inW, inH := cw-2*bw-2, H-2*bh
	if inW < 12 || inH < 1 {
		return
	}
	scale := 1
	switch {
	case inW >= 150 && inH >= 40:
		scale = 3
	case inW >= 92 && inH >= 26:
		scale = 2
	}
	lw := logoW * scale
	logoOK := inW >= lw
	blockW := min(inW, max(lw, 46))
	x0 := (cw - blockW) / 2

	// the script: what is on the screen, top to bottom
	type row struct {
		kind string
		h    int
	}
	rows := []row{{"head", 1}, {"gap", 1}, {"mem", 1}, {"tape", 1}, {"audio", 1}, {"gap", 1}, {"load", 1}, {"gap", 1}, {"logo", 3 * scale}, {"gap", 1}, {"greet", 1}, {"sub", 1}}
	if !logoOK {
		rows = []row{{"head", 1}, {"gap", 1}, {"mem", 1}, {"tape", 1}, {"audio", 1}, {"gap", 1}, {"load", 1}, {"gap", 1}, {"name", 1}, {"greet", 1}, {"sub", 1}}
	}
	total := func() (n int) {
		for _, r := range rows {
			n += r.h
		}
		return
	}
	drop := func(kind string) bool {
		for i := len(rows) - 1; i >= 0; i-- {
			if rows[i].kind == kind {
				rows = append(rows[:i], rows[i+1:]...)
				return true
			}
		}
		return false
	}
	for _, k := range []string{"gap", "gap", "gap", "gap", "audio", "head", "sub", "tape", "mem", "load"} {
		if total() <= inH {
			break
		}
		drop(k)
	}
	if scale > 1 { // room to breathe on a big tube
		for i := 0; i < len(rows); i++ {
			if rows[i].kind == "logo" || rows[i].kind == "greet" {
				rows = append(rows[:i], append([]row{{"gap", 1}}, rows[i:]...)...)
				i++
			}
		}
	}

	text := mustHex(th.Text)
	dim := mustHex(th.Dim)
	blink := time.Now().UnixMilli()/160%2 == 0
	cursor := func(x, y int) {
		if blink {
			cv.set(x, y, '█', retroAnimAmber)
		}
	}
	put := func(x, y int, s string, col [3]float64) int {
		for _, r := range s {
			if x >= cw-bw-1 {
				break
			}
			cv.set(x, y, r, col)
			x += runewidth.RuneWidth(r)
		}
		return x
	}
	// a self-test line: label, dots running to the right, OK at the end
	check := func(y int, label string, t0, t1 float64) {
		if t < t0 {
			return
		}
		k := clamp01((t - t0) / (t1 - t0))
		x := put(x0, y, label, text)
		dots := min(blockW, 30) - (x - x0) - 4
		n := int(k * float64(dots))
		x = put(x+1, y, strings.Repeat(".", max(0, n)), dim)
		if k >= 1 {
			put(x0+min(blockW, 30)-2, y, "OK", retroAnimAmber)
		} else {
			cursor(x, y)
		}
	}

	y := bh + (inH-total())/2
	for _, r := range rows {
		switch r.kind {
		case "head":
			if t >= retroAOpen0 {
				s := "BLANKCLOUD ROM BIOS"
				if AppVersion != "dev" {
					s += " v" + AppVersion
				}
				x := x0
				for i, ch := range []rune(trunc(s, blockW)) {
					cv.set(x, y, ch, lerp3(th.A, th.B, float64(i)/float64(max(1, len(s)-1))))
					x++
				}
				right := "(C) 1987"
				if blockW >= len(s)+len(right)+3 {
					put(x0+blockW-len(right), y, right, dim)
				}
			}
		case "mem":
			if t >= 0.17 {
				k := clamp01((t - 0.17) / 0.09)
				x := put(x0, y, "MEMORY TEST", text)
				kb := int(k*40) * 16
				x = put(x+2, y, strconv.Itoa(kb)+"K", lerp3(th.A, text, 0.3))
				if k >= 1 {
					put(x+1, y, "OK", retroAnimAmber)
				} else {
					cursor(x, y)
				}
			}
		case "tape":
			check(y, "TAPE DECK", 0.265, 0.31)
		case "audio":
			check(y, "AUDIO OUT", 0.31, 0.355)
		case "load":
			if t >= 0.355 {
				s := []rune(`LOAD "BLANKCLOUD"`)
				n := min(len(s), int((t-0.355)/0.07*float64(len(s)+1)))
				x := put(x0, y, "> ", retroAnimAmber)
				x = put(x, y, string(s[:n]), text)
				if t < 0.5 {
					cursor(x, y)
				}
			}
		case "name": // no room for the big logo
			if t >= retroAData-0.03 {
				s := spaced("BLANKCLOUD", blockW)
				cv.text(s, -1, y, th.A, th.B, smooth(retroAData-0.03, retroAData+0.03, t), -100, -1)
			}
		case "logo":
			// the logo arrives like a picture from tape: left to right, the write head white
			k := (t - (retroAData - 0.04)) / 0.12
			if k > 0 {
				head := k * float64(lw+6)
				lx := (cw - lw) / 2
				for _, c := range logoCells() {
					for dy := 0; dy < scale; dy++ {
						for dx := 0; dx < scale; dx++ {
							px := c.x*scale + dx
							if float64(px) > head {
								continue
							}
							// enlarge in half-rows: the cell is 2·scale half-rows tall
							ch := c.r
							if scale > 1 {
								on := func(sub int) bool {
									switch c.r {
									case '▀':
										return sub < scale
									case '▄':
										return sub >= scale
									}
									return true
								}
								top, bot := on(2*dy), on(2*dy+1)
								switch {
								case top && bot:
									ch = '█'
								case top:
									ch = '▀'
								case bot:
									ch = '▄'
								default:
									continue
								}
							}
							col := lerp3(th.A, th.B, float64(px)/float64(lw))
							col = lerp3(col, retroAnimBeam, 0.85*clamp01(1-(head-float64(px))/5))
							cv.set(lx+px, y+c.y*scale+dy, ch, col)
						}
					}
				}
			}
		case "greet":
			if t >= 0.53 {
				s := []rune(spaced(greeting(), blockW))
				n := min(len(s), int((t-0.53)/0.07*float64(len(s)+1)))
				gx := (cw - runewidth.StringWidth(string(s))) / 2
				x := gx
				for i := 0; i < n; i++ {
					cv.set(x, y, s[i], lerp3(th.B, th.A, float64(i)/float64(max(1, len(s)-1))))
					x += runewidth.RuneWidth(s[i])
				}
				if n < len(s) {
					cursor(x, y)
				}
			}
		case "sub":
			if t >= 0.6 {
				cv.text(T("an.sub"), -1, y, dim, th.C, smooth(0.6, 0.65, t), -100, -1)
			}
		}
		y += r.h
	}
}

// retroAnimStripe: the border color of one half-row — plain, pilot tone, data
func retroAnimStripe(sy int, seed int64, t, el float64) [3]float64 {
	switch {
	case t < retroAPilot:
		return anFade(th.C, 0.42)
	case t < retroAData:
		// pilot tone: even thick bars rolling up
		if int(math.Floor((float64(sy)+el*46)/3))%2 == 0 {
			return anFade(th.A, 0.9)
		}
		return anFade(th.C, 0.75)
	}
	// data: thin uneven bars, a new pattern many times a second
	frame := int64(el * 22)
	h := retroAnimHash(int64(sy)*7919 + frame*104729 + seed)
	if h&3 == 0 { // some bars are two half-rows thick
		h = retroAnimHash(int64(sy-1)*7919 + frame*104729 + seed)
	}
	if h&4 == 0 {
		return anFade(th.B, 0.9)
	}
	return anFade(mustHex(th.Play), 0.8)
}

func retroAnimHash(n int64) uint32 {
	x := uint64(n)
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	x *= 0xc4ceb9fe1a85ec53
	x ^= x >> 33
	return uint32(x)
}

// retroAnimTube: scanlines (every other row dimmer) and a soft glow line drifting down
func retroAnimTube(cv *acanvas, el float64) {
	glow := math.Mod(el*float64(cv.h)*0.55, float64(cv.h)+6) - 3
	for y := 0; y < cv.h; y++ {
		k := 1.0
		if y%2 == 1 {
			k = 0.72
		}
		g := 0.22 * clamp01(1-math.Abs(float64(y)-glow)/2.5)
		for x := 0; x < cv.w; x++ {
			c := &cv.c[y*cv.w+x]
			if c.r == ' ' && !c.hasBg {
				continue
			}
			c.fg = anFade(lerp3(c.fg, retroAnimBeam, g), k)
			if c.hasBg {
				c.bg = anFade(lerp3(c.bg, retroAnimBeam, g), k)
			}
		}
	}
}

// retroAnimLine: the beam squeezed into one row — half width hw cells around the centre;
// below one cell it is the dot
func retroAnimLine(cv *acanvas, y int, hw, alpha float64) {
	if alpha <= 0.01 {
		return
	}
	cx := float64(cv.w-1) / 2
	if hw < 1.2 {
		r := '■'
		switch {
		case alpha < 0.3:
			r = '·'
		case alpha < 0.6:
			r = '•'
		}
		cv.set(int(cx+0.5), y, r, anFade(retroAnimBeam, 0.25+0.75*alpha))
		if alpha > 0.5 {
			for _, dx := range []int{-1, 1} {
				cv.set(int(cx+0.5)+dx, y, '░', anFade(th.A, (alpha-0.5)*0.9))
			}
		}
		return
	}
	bar := '━'
	if legacyConsole {
		bar = '═'
	}
	for x := int(cx - hw); x <= int(cx+hw+0.5); x++ {
		d := math.Abs(float64(x)-cx) / hw // 0 centre … 1 tip
		col := lerp3(retroAnimBeam, th.A, d*d*0.7)
		cv.set(x, y, bar, anFade(col, alpha*(1-0.35*d*d)))
		// the glow above and below, strongest in the middle
		if g := alpha * (1 - d) * 0.5; g > 0.08 {
			r := '░'
			if g > 0.33 {
				r = '▒'
			}
			cv.set(x, y-1, r, anFade(th.A, g))
			cv.set(x, y+1, r, anFade(th.A, g))
		}
	}
}

// retroAnimRow renders one canvas row from column x0 to the right edge
func retroAnimRow(cv *acanvas, y, x0 int) string {
	var sb strings.Builder
	styled := false
	for x := max(0, x0); x < cv.w; x++ {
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

// retroAnimTint pushes the text colors of a ready interface line toward a color
// (backgrounds follow at a third of the strength, so the text stays readable)
func retroAnimTint(s string, to [3]float64, k float64) string {
	if k <= 0.001 {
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
		kk := k
		if p[1] == "48" {
			kk = k / 3
		}
		return p[1] + ";2;" + anNums(lerp3(c, to, kk))
	})
}

// ---------- farewell ----------

func retroAnimOutro(a *animState, uiLines []string, cw, H int, t float64) []string {
	if t <= 0 {
		return uiLines
	}
	const (
		fall0 = 0.50 // the picture starts to collapse
		fall1 = 0.66 // it is one line
		line1 = 0.82 // the line is a dot
		dot1  = 0.98 // the dot is gone
	)
	mid := float64(H-1) / 2
	out := make([]string, H)

	// the collapsed picture: a line, then a dot
	if t >= fall1 {
		cv := newACanvas(cw, H)
		hw := (1 - smooth(fall1, line1, t)) * float64(cw) / 2
		al := 1.0
		if t > line1 {
			hw = 0
			al = 1 - smooth(line1, dot1, t)
		}
		retroAnimLine(cv, int(mid+0.5), hw, al)
		for y := range out {
			out[y] = retroAnimRow(cv, y, 0)
		}
		return out
	}

	// the frame before the collapse: the dimmed interface with the "tape stopped" strip
	frame := make([]string, H)
	dimK := 1 - 0.62*smooth(0, 0.2, t)
	scan := 0.26 * smooth(0, 0.12, t)
	for y := 0; y < H; y++ {
		k := dimK
		if y%2 == 1 {
			k *= 1 - scan
		}
		frame[y] = fadeANSI(uiLines[y], k)
	}
	target := 6
	switch {
	case H < 6:
		target = 1
	case H < 10:
		target = 3
	}
	n := int(smooth(0.02, 0.13, t)*float64(target) + 0.5)
	if n > 0 {
		cv := newACanvas(cw, H)
		y0 := int(mid+0.5) - n/2
		y0 = max(0, min(H-n, y0))
		edge := '═'
		for x := 0; x < cw; x++ {
			d := math.Abs(float64(x)-float64(cw)/2) / (float64(cw) / 2)
			col := anFade(lerp3(th.A, th.C, d), 0.9)
			if n >= 2 {
				cv.set(x, y0, edge, col)
				cv.set(x, y0+n-1, edge, col)
			}
		}
		if n == target {
			bye := []rune(spaced(T("an.bye"), cw-4))
			typed := min(len(bye), int(smooth(0.13, 0.27, t)*float64(len(bye)+1)))
			stop := "■ STOP"
			msg := stop + "   " + strings.ToUpper(T("retro.an.stopped"))
			if runewidth.StringWidth(msg) > cw-4 {
				msg = stop
			}
			switch target {
			case 6:
				retroAnimStop(cv, msg, y0+1, smooth(0.1, 0.16, t))
				cv.text(string(bye), -1, y0+3, th.B, th.A, 1, -100, typed)
				cv.text(trunc(T("an.byeSub"), cw-4), -1, y0+4, mustHex(th.Dim), th.C, smooth(0.25, 0.33, t), -100, -1)
			default:
				cv.text(string(bye), -1, y0+n/2, th.B, th.A, 1, -100, typed)
			}
		}
		retroAnimTube(cv, t*a.dur.Seconds())
		for y := y0; y < y0+n; y++ {
			frame[y] = retroAnimRow(cv, y, 0)
		}
	}
	if t < fall0 {
		return frame
	}

	// the collapse: the picture is squeezed toward the middle row and burns white
	c := smooth(fall0, fall1, t)
	hh := (1 - c) * (mid + 0.5)
	for y := 0; y < H; y++ {
		d := float64(y) - mid
		if math.Abs(d) > hh+0.01 {
			out[y] = ""
			continue
		}
		src := int(mid + d/math.Max(0.02, 1-c) + 0.5)
		src = max(0, min(H-1, src))
		out[y] = retroAnimTint(frame[src], retroAnimBeam, 0.25+0.75*c)
	}
	return out
}

// retroAnimStop: the centered "■ STOP   TAPE STOPPED" line, the square in amber
func retroAnimStop(cv *acanvas, msg string, y int, alpha float64) {
	x := (cv.w - runewidth.StringWidth(msg)) / 2
	text := mustHex(th.Text)
	for i, r := range []rune(msg) {
		col := text
		if i < 6 {
			col = retroAnimAmber
		}
		if r != ' ' {
			cv.set(x, y, r, anFade(col, alpha))
		}
		x += runewidth.RuneWidth(r)
	}
}
