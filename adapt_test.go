package main

import (
	"math/rand"
	"testing"
)

// seeded randomness and no previous accent; both restored after the test
func seedCover(t *testing.T) {
	r, h := coverRand, accentHue
	coverRand, accentHue = rand.New(rand.NewSource(7)).Intn, -1
	t.Cleanup(func() { coverRand, accentHue = r, h })
}

// bands of grey, near-black, near-white, red and blue
func bandCover() *Cover {
	c := newCover(texN)
	for y := 0; y < texN; y++ {
		col := [3]uint8{128, 128, 128}
		switch {
		case y >= 38:
			col = [3]uint8{40, 80, 220}
		case y >= 28:
			col = [3]uint8{220, 40, 40}
		case y >= 19:
			col = [3]uint8{245, 240, 250}
		case y >= 10:
			col = [3]uint8{15, 10, 25}
		}
		for x := 0; x < texN; x++ {
			c.px[y*texN+x] = col
		}
	}
	return c
}

func TestCoverAccentRandomSpot(t *testing.T) {
	seedCover(t)
	c := bandCover()
	red, blue := 0, 0
	for i := 0; i < 200; i++ {
		accentHue = -1 // no preference: plain random spots
		col := coverAccent(c)
		h, s, l := rgbToHSL(col)
		if s < 0.28 || l < 0.25 || l > 0.85 {
			t.Fatalf("draw %d: grey / dark / washed-out accent %v", i, col)
		}
		switch {
		case hueDist(h, 0) < 10:
			red++
		case hueDist(h, 225) < 10:
			blue++
		default:
			t.Fatalf("draw %d: hue %.0f is neither region (an edge got mixed?)", i, h)
		}
		if _, _, l := rgbToHSL(themeFromCover(c).A); l < 0.49 {
			t.Fatalf("draw %d: adapted accent too dark (%.2f)", i, l)
		}
	}
	if red < 40 || blue < 40 {
		t.Errorf("both regions should come up: red %d, blue %d", red, blue)
	}
}

func TestCoverAccentPrefersOtherHue(t *testing.T) {
	seedCover(t)
	c := bandCover()
	prev, _, _ := rgbToHSL(coverAccent(c))
	for i := 0; i < 50; i++ {
		h, _, _ := rgbToHSL(coverAccent(c))
		if hueDist(h, prev) < 35 {
			t.Fatalf("pick %d: hue %.0f right after %.0f, the other region was ignored", i, h, prev)
		}
		prev = h
	}
}

func TestCoverAccentGreyFallback(t *testing.T) {
	seedCover(t)
	c := newCover(texN)
	for i := range c.px {
		v := uint8(i * 7 % 256)
		c.px[i] = [3]uint8{v, v, v}
	}
	if got := coverAccent(c); got != [3]float64{184, 196, 214} {
		t.Errorf("grey cover: %v, want the silver fallback", got)
	}
	if accentHue != -1 {
		t.Errorf("a fallback should not count as a previous hue: %.0f", accentHue)
	}
}

func TestCoverAccentSingleHue(t *testing.T) {
	seedCover(t)
	c := newCover(texN)
	for i := range c.px {
		g := uint8(120 + i%100) // one green, several shades
		c.px[i] = [3]uint8{g / 4, g, g / 3}
	}
	for i := 0; i < 20; i++ {
		col := coverAccent(c)
		if h, s, _ := rgbToHSL(col); hueDist(h, 135) > 15 || s < 0.28 {
			t.Fatalf("draw %d: %v is not the cover's green", i, col)
		}
	}
	if d := defaultCover(); d != nil {
		coverAccent(d) // the stock disc works too
	}
}
