package main

import (
	"regexp"
	"strings"
	"unicode"
)

// search sources in Tab order. YTM (YouTube Music songs/albums/artists) is the default.
var searchSources = []string{"ytm", "yt", "sc", "lib"}

var srcLabel = map[string]string{"ytm": "YTM", "yt": "YT", "sc": "SC", "lib": "LIB"}

func nextSource(cur string, d int) string {
	for i, s := range searchSources {
		if s == cur {
			return searchSources[((i+d)%len(searchSources)+len(searchSources))%len(searchSources)]
		}
	}
	return searchSources[0]
}

// ---------- junk filter ----------

var junkTitleRe = regexp.MustCompile(`(?i)karaoke|караоке|минусовка|\b8d\b|nightcore|\(instrumental\)`)

// cleanResults drops SoundCloud 30-second previews, karaoke / 8D / nightcore uploads,
// hour-long videos (concerts, mixes) and duplicates of the same song
func cleanResults(ts []Track) []Track {
	seen := map[string]bool{}
	var out []Track
	for _, t := range ts {
		if t.Kind != "" {
			out = append(out, t)
			continue
		}
		if t.Source == "sc" && t.Duration >= 29 && t.Duration <= 31 {
			continue
		}
		if t.Duration > 20*60 || junkTitleRe.MatchString(t.Title) {
			continue
		}
		k := normWords(t.Artist) + "|" + normWords(t.Title)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}

func normWords(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(sanitize(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---------- library search ----------

// libFilter finds tracks in your own playlists; every word of the query must match
func libFilter(lists []*Playlist, q string) []Track {
	words := strings.Fields(strings.ToLower(sanitize(q)))
	if len(words) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []Track
	for _, p := range lists {
		for _, t := range p.Tracks {
			hay := strings.ToLower(sanitize(t.Title + " " + t.Artist))
			ok := true
			for _, w := range words {
				if !strings.Contains(hay, w) {
					ok = false
					break
				}
			}
			if ok && !seen[trackKey(t)] {
				seen[trackKey(t)] = true
				out = append(out, t)
			}
		}
	}
	return out
}
