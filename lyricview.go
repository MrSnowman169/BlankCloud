package main

import (
	"image"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-runewidth"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Karaoke lyrics panel: the line being sung is drawn big (a system monospace
// font rasterized into half-block pixels) and bright, the others small and the
// farther away the dimmer; stars twinkle in the corners. ↑ / ↓ change the size:
//   1 plain · 2 spaced bold · 3 big · 4 huge (3–4 need a system font, else 2)

const (
	lyrSizes   = 4
	lyrDefault = 3
)

// ---------- a tiny cell canvas ----------

type kcell struct {
	s      string // "" = covered by the wide rune on the left
	fg, bg [3]float64
	hasBg  bool
	bold   bool
	set    bool // something is drawn here (stars stay away)
}

type kcanvas struct {
	w, h  int
	cells []kcell
}

func newCanvas(w, h int) *kcanvas {
	c := &kcanvas{w: w, h: h, cells: make([]kcell, w*h)}
	for i := range c.cells {
		c.cells[i].s = " "
	}
	return c
}

func (c *kcanvas) at(x, y int) *kcell {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return nil
	}
	return &c.cells[y*c.w+x]
}

// text writes s at x, y (runewidth aware)
func (c *kcanvas) text(x, y int, s string, fg [3]float64, bold bool) {
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if cl := c.at(x, y); cl != nil && x+rw <= c.w {
			*cl = kcell{s: string(r), fg: fg, bold: bold, set: true}
			if rw == 2 {
				if n := c.at(x+1, y); n != nil {
					*n = kcell{s: "", set: true}
				}
			}
		}
		x += rw
	}
}

func (c *kcanvas) lines() []string {
	out := make([]string, c.h)
	for y := 0; y < c.h; y++ {
		var sb strings.Builder
		last := ""
		for x := 0; x < c.w; x++ {
			cl := c.cells[y*c.w+x]
			if cl.s == "" {
				continue
			}
			code := "\x1b[0m"
			if cl.set || cl.s != " " {
				code += "\x1b[38;2;" + rgbNums(cl.fg) + "m"
				if cl.hasBg {
					code += "\x1b[48;2;" + rgbNums(cl.bg) + "m"
				}
				if cl.bold {
					code += "\x1b[1m"
				}
			}
			if code != last {
				sb.WriteString(code)
				last = code
			}
			sb.WriteString(cl.s)
		}
		sb.WriteString("\x1b[0m")
		out[y] = sb.String()
	}
	return out
}

// ---------- big text from a system font ----------

var (
	bigFontOnce sync.Once
	bigFontData *opentype.Font
	bigFaces    = map[int]font.Face{}
	bigFaceMu   sync.Mutex
)

func fontCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		d := filepath.Join(os.Getenv("WINDIR"), "Fonts")
		return []string{filepath.Join(d, "consolab.ttf"), filepath.Join(d, "consola.ttf"), filepath.Join(d, "lucon.ttf"), filepath.Join(d, "courbd.ttf")}
	case "darwin":
		return []string{"/System/Library/Fonts/Supplemental/Courier New Bold.ttf", "/Library/Fonts/Courier New Bold.ttf",
			"/System/Library/Fonts/Supplemental/Arial Bold.ttf"}
	}
	return []string{"/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf", "/usr/share/fonts/TTF/DejaVuSansMono-Bold.ttf",
		"/usr/share/fonts/dejavu/DejaVuSansMono-Bold.ttf", "/usr/share/fonts/dejavu-sans-mono-fonts/DejaVuSansMono-Bold.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationMono-Bold.ttf", "/usr/share/fonts/liberation-mono/LiberationMono-Bold.ttf",
		"/usr/share/fonts/truetype/freefont/FreeMonoBold.ttf", "/usr/share/fonts/noto/NotoSansMono-Bold.ttf"}
}

func bigFace(px int) font.Face {
	bigFontOnce.Do(func() {
		for _, p := range fontCandidates() {
			if b, err := os.ReadFile(p); err == nil {
				if f, err := opentype.Parse(b); err == nil {
					bigFontData = f
					return
				}
			}
		}
	})
	if bigFontData == nil {
		return nil
	}
	bigFaceMu.Lock()
	defer bigFaceMu.Unlock()
	if f, ok := bigFaces[px]; ok {
		return f
	}
	f, err := opentype.NewFace(bigFontData, &opentype.FaceOptions{Size: float64(px), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	bigFaces[px] = f
	return f
}

// bigText rasterizes s (wrapped to fit w cells) into half-block rows; returns
// per-row alpha masks (w × rows*2 sub-pixels) and how many cells each uses
type bigRow struct {
	alpha *image.Alpha
	width int // used sub-pixel columns
}

func bigText(face font.Face, s string, w int) []bigRow {
	m := face.Metrics()
	lineH := (m.Ascent + m.Descent).Ceil()
	lineH += lineH % 2 // whole rows of half-blocks
	// greedy word wrap by measured width
	var rows []string
	cur := ""
	for _, word := range strings.Fields(s) {
		try := strings.TrimSpace(cur + " " + word)
		if cur != "" && font.MeasureString(face, try).Ceil() > w {
			rows = append(rows, cur)
			cur = word
		} else {
			cur = try
		}
	}
	if cur != "" {
		rows = append(rows, cur)
	}
	var out []bigRow
	for _, r := range rows {
		img := image.NewAlpha(image.Rect(0, 0, w, lineH))
		width := min(w, font.MeasureString(face, r).Ceil())
		d := font.Drawer{Dst: img, Src: image.Opaque, Face: face, Dot: fixed.P((w-width)/2, m.Ascent.Ceil())}
		d.DrawString(r)
		out = append(out, bigRow{img, width})
	}
	return out
}

// ---------- stars ----------

type kstar struct {
	x, y  int
	phase float64
	speed float64
	glyph int
}

var starCache struct {
	w, h  int
	stars []kstar
}

// cornerStars: more of them the closer to a corner
func cornerStars(w, h int) []kstar {
	if starCache.w == w && starCache.h == h {
		return starCache.stars
	}
	rng := rand.New(rand.NewSource(int64(w*131 + h)))
	var st []kstar
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx := math.Min(float64(x), float64(w-1-x)) / math.Max(1, float64(w)/2)
			dy := math.Min(float64(y), float64(h-1-y)) / math.Max(1, float64(h)/2)
			corner := 1 - math.Min(1, math.Hypot(dx, dy*1.3)*1.6)
			if rng.Float64() < 0.005+0.16*corner*corner {
				st = append(st, kstar{x, y, rng.Float64() * 2 * math.Pi, 0.6 + rng.Float64()*1.8, rng.Intn(4)})
			}
		}
	}
	starCache.w, starCache.h, starCache.stars = w, h, st
	return st
}

func (c *kcanvas) stars(now time.Time) {
	glyphs := []string{"·", "✦", "⋆", "✧"}
	if legacyConsole {
		glyphs = []string{"·", "*", "+", "·"}
	}
	t := float64(now.UnixMilli()) / 1000
	for _, s := range cornerStars(c.w, c.h) {
		cl := c.at(s.x, s.y)
		if cl == nil || cl.set {
			continue
		}
		b := 0.5 + 0.5*math.Sin(t*s.speed+s.phase)
		b = b * b * b // mostly faint, short bright twinkles
		if b < 0.05 {
			continue
		}
		g := glyphs[s.glyph]
		if b > 0.75 && s.glyph == 0 {
			g = glyphs[1]
		}
		col := lerp3([3]float64{11, 14, 20}, lerp3(th.C, th.B, float64(s.glyph)/3), 0.25+0.75*b)
		*cl = kcell{s: g, fg: col}
	}
}

// ---------- the panel ----------

func lyrSize(cfg *Config) int {
	if cfg.KaraokeSize < 1 || cfg.KaraokeSize > lyrSizes {
		return lyrDefault
	}
	return cfg.KaraokeSize
}

func (m *model) stepLyrSize(d int) {
	n := max(1, min(lyrSizes, lyrSize(m.cfg)+d))
	m.cfg.KaraokeSize = n
	m.cfg.Save()
	m.setStatus(okMsg(Tf("lyrSize", n, lyrSizes)))
}

// viewLyrics draws the lyrics area (w × h cells) around the current line
func (m *model) viewLyrics(l *lyrics, w, h int) []string {
	c := newCanvas(w, h)
	bg := [3]float64{11, 14, 20}
	if l == nil || len(l.lines) == 0 {
		c.stars(time.Now())
		return c.lines()
	}
	cur := l.current(m.pos, m.dur)
	size := lyrSize(m.cfg)
	text := func(i int) string {
		if i < 0 || i >= len(l.lines) {
			return ""
		}
		if s := strings.TrimSpace(l.lines[i].text); s != "" {
			return sanitize(s)
		}
		return "♪"
	}
	// the current line block
	ci := max(0, cur)
	var face font.Face
	if size >= 3 {
		room := h - 4 // huge: the whole panel; big: half of it, the neighbours stay visible
		if size == 3 {
			room = h / 2
		}
		face = fitFace(text(ci), map[int]int{3: 10, 4: 14}[size], w-2, room)
		if face == nil {
			size = 2
		}
	}
	var block [][]kcell
	switch {
	case face != nil:
		for _, br := range bigText(face, text(ci), w-2) {
			rows := br.alpha.Bounds().Dy() / 2
			for r := 0; r < rows; r++ {
				line := make([]kcell, w)
				for x := 0; x < w; x++ {
					line[x] = kcell{s: " "}
					if x == 0 || x == w-1 {
						continue
					}
					a1 := float64(br.alpha.AlphaAt(x-1, r*2).A) / 255
					a2 := float64(br.alpha.AlphaAt(x-1, r*2+1).A) / 255
					if a1 < 0.08 && a2 < 0.08 {
						continue
					}
					k := float64(x) / float64(w)
					col := lerp3(th.A, th.B, k)
					if cur < 0 {
						col = lerp3(th.C, th.A, 0.4)
					}
					top, bot := lerp3(bg, col, a1), lerp3(bg, col, a2)
					line[x] = kcell{s: "▀", fg: top, bg: bot, hasBg: true, set: true}
				}
				block = append(block, line)
			}
		}
	default:
		s := text(ci)
		if size == 2 {
			s = strings.Join(strings.Split(s, ""), " ")
		}
		s = trunc(s, w-2)
		line := make([]kcell, w)
		for x := range line {
			line[x] = kcell{s: " "}
		}
		tmp := &kcanvas{w: w, h: 1, cells: line}
		tmp.text((w-runewidth.StringWidth(s))/2, 0, s, th.A, true)
		block = append(block, line)
	}
	// place: the block in the middle, the other lines above and below
	gap := 1
	if size == 1 {
		gap = 0
	}
	top := (h - len(block)) / 2
	for r, line := range block {
		if y := top + r; y >= 0 && y < h {
			copy(c.cells[y*w:(y+1)*w], line)
		}
	}
	small := func(i, y, dist int) {
		s := trunc(text(i), w-4)
		if s == "" || y < 0 || y >= h {
			return
		}
		fade := math.Max(0.12, 0.62-0.11*float64(dist-1))
		col := lerp3(bg, mustHex(th.Text), fade)
		if i < cur {
			col = lerp3(bg, mustHex(th.Dim), fade*0.8)
		}
		c.text((w-runewidth.StringWidth(s))/2, y, s, col, false)
	}
	for k, y := 1, top-1-gap; y >= 0; k, y = k+1, y-1-gap {
		small(ci-k, y, k)
	}
	for k, y := 1, top+len(block)+gap; y < h; k, y = k+1, y+1+gap {
		small(ci+k, y, k)
	}
	c.stars(time.Now())
	return c.lines()
}

// fitFace: the biggest face up to px in which every word fits the width and
// the wrapped line fits the height (nil = no system font)
func fitFace(s string, px, w, h int) font.Face {
	for ; px >= 8; px -= 2 {
		f := bigFace(px)
		if f == nil {
			return nil
		}
		ok := true
		for _, word := range strings.Fields(s) {
			if font.MeasureString(f, word).Ceil() > w {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		lineH := (f.Metrics().Ascent + f.Metrics().Descent).Ceil()
		if rows := len(bigText(f, s, w)); rows*(lineH+lineH%2)/2 <= h {
			return f
		}
	}
	return nil
}
