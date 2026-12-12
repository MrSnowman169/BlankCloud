package main

import "testing"

// every built-in theme keeps the selection readable: the dark text on the accent needs a light accent
func TestThemesReadable(t *testing.T) {
	seen := map[string]bool{}
	for _, x := range themes {
		if seen[x.Name] {
			t.Errorf("theme %q twice", x.Name)
		}
		seen[x.Name] = true
		if _, _, l := rgbToHSL(x.A); l < 0.49 { // as light as the oldest themes (neon: 0.50)
			t.Errorf("theme %q: accent too dark for the selection (lightness %.2f)", x.Name, l)
		}
		for _, h := range []string{x.Text, x.Dim, x.Deep, x.Play} {
			if _, ok := parseHex(h); !ok {
				t.Errorf("theme %q: bad color %q", x.Name, h)
			}
		}
	}
	if len(themes) < 10 {
		t.Errorf("%d built-in themes", len(themes))
	}
}
