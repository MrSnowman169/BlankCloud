package main

import (
	"math"
	"time"
)

// "adapted" theme: the whole interface takes its colors from the cover of the
// playing track and flows smoothly to the next cover's colors.

var adaptedTheme = func() Theme { t := autoTheme(defaultAccent); t.Name = "adapted"; return t }()

const adaptFade = 900 * time.Millisecond

// coverAccent picks the cover's most prominent vivid color (hue histogram
// weighted by saturation and brightness); grey covers give a cool silver
func coverAccent(c *Cover) [3]float64 {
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
