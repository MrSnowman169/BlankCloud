package main

import (
	"slices"
	"testing"
)

func TestLayoutConf(t *testing.T) {
	c := &Config{}
	if l := c.layout(); !slices.Equal(l.Order, []string{"now", "pl", "tr"}) || l.NowW != 40 {
		t.Fatalf("default layout: %+v", l)
	}
	// a broken config.json comes back in range
	c.Layout = &LayoutConf{Order: []string{"pl", "pl", "x"}, NowW: 500, PlW: 1, Cover: 5, Hide: []string{"now", "tr", "tr"}}
	l := c.layout()
	if !slices.Equal(l.Order, []string{"now", "pl", "tr"}) || l.NowW != layNowMax || l.PlW != layPlMin || l.Cover != layCoverMin {
		t.Fatalf("clamped: %+v", l)
	}
	if !slices.Equal(l.Hide, []string{"tr"}) {
		t.Fatalf("hide: %v", l.Hide)
	}

	l = defaultLayout()
	l = l.move("now", 1) // the now column one step to the right
	if !slices.Equal(l.Order, []string{"pl", "now", "tr"}) {
		t.Fatalf("move: %v", l.Order)
	}
	l = l.move("pl", -1) // already the first: stays
	if l.Order[0] != "pl" {
		t.Fatalf("move past the edge: %v", l.Order)
	}
	if l = l.resize("tr", 1); l.PlW != 28 { // a wider track list is a narrower playlist one
		t.Fatalf("resize tr: %d", l.PlW)
	}
	if l = l.toggle("pl"); !l.hidden("pl") {
		t.Fatal("pl not hidden")
	}
	if l = l.toggle("pl"); l.hidden("pl") {
		t.Fatal("pl still hidden")
	}
	if l = l.move("cover", 1); !l.CoverLow {
		t.Fatal("cover not under the buttons")
	}
}

func TestLayoutWidths(t *testing.T) {
	for _, W := range []int{60, 80, 120, 200} {
		l := defaultLayout()
		for _, hide := range [][]string{nil, {"pl"}, {"tr"}, {"pl", "tr"}} {
			l.Hide = hide
			sum := 0
			for i, w := range l.widths(W) {
				if l.hidden(l.Order[i]) != (w == 0) {
					t.Fatalf("W=%d hide=%v: %s is %d wide", W, hide, l.Order[i], w)
				}
				if w != 0 && w < 14 {
					t.Fatalf("W=%d hide=%v: %s only %d wide", W, hide, l.Order[i], w)
				}
				sum += w
			}
			if sum != W {
				t.Fatalf("W=%d hide=%v: columns add up to %d", W, hide, sum)
			}
		}
	}
}
