package main

import (
	"math"
	"math/rand"
	"time"
)

// "adapted" theme: the whole interface takes its colors from the cover of the
// playing track and flows smoothly to the next cover's colors.

var adaptedTheme = func() Theme { t := autoTheme(defaultAccent); t.Name = "adapted"; return t }()

const adaptFade = 900 * time.Millisecond

// coverRand picks the random spot of the cover; tests swap it for a seeded one
var coverRand = rand.Intn

// accentHue: hue of the previous accent (-1: none), so the next track of the
// same album takes a differently colored spot when the cover has one
var accentHue = -1.0

// coverAccent takes the color of a random vivid spot of the cover, a new one
// for every track; grey / black-and-white covers fall back to the most
// prominent color, or a cool silver
func coverAccent(c *Cover) [3]float64 {
	col, ok := coverSpot(c, accentHue)
	if !ok {
		accentHue = -1
		return coverProminent(c)
	}
	accentHue, _, _ = rgbToHSL(col)
	return col
}

func hueDist(a, b float64) float64 {
	d := math.Abs(a - b)
	return math.Min(d, 360-d)
}

// coverSpot: a random pixel that is neither grey nor too dark nor washed-out,
// preferably 35°+ away from prevHue, averaged with its like-colored 3×3
// neighbours; false when under 1% of the cover qualifies
func coverSpot(c *Cover, prevHue float64) ([3]float64, bool) {
	if c == nil || c.n <= 0 || len(c.px) != c.n*c.n {
		return [3]float64{}, false
	}
	hue := make([]float64, len(c.px)) // -1: not a candidate
	var all, far []int
	for i, p := range c.px {
		h, s, l := rgbToHSL([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		hue[i] = -1
		if s < 0.28 || l < 0.25 || l > 0.85 {
			continue
		}
		hue[i] = h
		all = append(all, i)
		if prevHue >= 0 && hueDist(h, prevHue) >= 35 {
			far = append(far, i)
		}
	}
	if len(all) == 0 || len(all) < len(c.px)/100 {
		return [3]float64{}, false
	}
	pool := all
	if len(far) > 0 && len(far) >= len(c.px)/200 { // a stray pixel or two is no "other color"
		pool = far
	}
	i := pool[coverRand(len(pool))]
	x, y := i%c.n, i/c.n
	var sum [3]float64
	k := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= c.n || ny >= c.n {
				continue
			}
			j := ny*c.n + nx
			if hue[j] < 0 || hueDist(hue[j], hue[i]) > 30 { // an edge must not muddy the color
				continue
			}
			for ch := range sum {
				sum[ch] += float64(c.px[j][ch])
			}
			k++
		}
	}
	return [3]float64{sum[0] / k, sum[1] / k, sum[2] / k}, true
}

// coverProminent picks the cover's most prominent vivid color (hue histogram
// weighted by saturation and brightness); grey covers give a cool silver
func coverProminent(c *Cover) [3]float64 {
	const bins = 24
	var w [bins]float64
	var sum [bins][3]float64
	for _, p := range c.px {
		col := [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
		h, s, l := rgbToHSL(col)
		if s < 0.18 || l < 0.12 || l > 0.92 {
			continue
		}
		k := s * (1 - math.Abs(l-0.5)*1.4)
		b := int(h/360*bins) % bins
		w[b] += k
		for i := range sum[b] {
			sum[b][i] += col[i] * k
		}
	}
	best := -1
	for i := range w {
		// neighbouring bins count a little: one hue split over two bins still wins
		if best < 0 || w[i]+0.5*(w[(i+1)%bins]+w[(i+bins-1)%bins]) > w[best]+0.5*(w[(best+1)%bins]+w[(best+bins-1)%bins]) {
			best = i
		}
	}
	if best < 0 || w[best] < float64(len(c.px))*0.01 {
		return [3]float64{184, 196, 214}
	}
	k := w[best]
	return [3]float64{sum[best][0] / k, sum[best][1] / k, sum[best][2] / k}
}

func themeFromCover(c *Cover) Theme {
	t := autoTheme(hexs(coverAccent(c)))
	t.Name = "adapted"
	return t
}

func lerpTheme(a, b Theme, k float64) Theme {
	hex := func(x, y string) string { return hexs(lerp3(mustHex(x), mustHex(y), k)) }
	return Theme{Name: b.Name, A: lerp3(a.A, b.A, k), B: lerp3(a.B, b.B, k), C: lerp3(a.C, b.C, k),
		Text: hex(a.Text, b.Text), Dim: hex(a.Dim, b.Dim), Deep: hex(a.Deep, b.Deep), Play: hex(a.Play, b.Play),
		Back: lerp3(a.Back, b.Back, k)}
}

// coverChanged: a new cover is on screen → the adapted palette follows it
func (m *model) coverChanged() {
	adaptedTheme = themeFromCover(m.cover)
	if th.Name == "adapted" {
		m.fadeFrom, m.fadeAt = th, time.Now()
	}
}

// adaptTick advances the color fade of the adapted theme
func (m *model) adaptTick(now time.Time) {
	if stillOn && !m.fadeAt.IsZero() { // the Static style: the new colors at once
		m.fadeAt = time.Time{}
		setTheme(adaptedTheme)
		return
	}
	if lowPerfOn {
		return // no color fades
	}
	if m.fadeAt.IsZero() || th.Name != "adapted" {
		return
	}
	k := float64(now.Sub(m.fadeAt)) / float64(adaptFade)
	if k >= 1 {
		m.fadeAt = time.Time{}
		setTheme(adaptedTheme)
		return
	}
	k = k * k * (3 - 2*k) // smoothstep
	setTheme(lerpTheme(m.fadeFrom, adaptedTheme, k))
}

func (m *model) toggleArt() {
	m.artMode ^= 1
	m.cfg.ArtMode = m.artMode
	m.cfg.Save()
}
