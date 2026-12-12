package main

import "testing"

func TestVersionNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.10", "1.9", true},
		{"1.00", "1.0", false},
		{"2.15-beta", "2.14", true},  // the beta is newer than the last release
		{"2.14", "2.15-beta", false}, // so a beta never "updates" back to it
		{"2.15", "2.15-beta", true},  // the release replaces its beta
		{"2.15-beta", "2.15", false},
		{"v2.15-rc", "2.15-beta", true},
		{"2.15-beta", "2.15-beta", false},
		{"2.15.1", "2.15-beta", true},
	} {
		if got := versionNewer(c.a, c.b); got != c.want {
			t.Errorf("versionNewer(%q, %q) = %v; want %v", c.a, c.b, got, c.want)
		}
	}
}
