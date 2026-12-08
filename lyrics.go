package main

import (
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Lyrics for the karaoke mode: LRCLIB (free, no key, time-synced lines),
// YouTube Music lyrics as a fallback (plain text).

type lyricLine struct {
	at   float64 // seconds; -1 for plain lyrics
	text string
}

type lyrics struct {
	lines  []lyricLine
	synced bool
}

const lrclibUA = "BlankCloud (https://github.com/MrSnowman169/BlankCloud)"

type lrcEntry struct {
	Artist   string  `json:"artistName"`
	Track    string  `json:"trackName"`
	Duration float64 `json:"duration"`
	Synced   string  `json:"syncedLyrics"`
	Plain    string  `json:"plainLyrics"`
	Instr    bool    `json:"instrumental"`
}

var lyricJunkRe = regexp.MustCompile(`(?i)\s*[\(\[](feat|ft\.|prod|official|lyric|audio|video|remaster|explicit)[^\)\]]*[\)\]]`)

func fetchLyrics(t Track, dur float64) (*lyrics, error) {
	title := strings.TrimSpace(lyricJunkRe.ReplaceAllString(t.Title, ""))
	artist := mainArtist(t.Artist)
	hdr := map[string]string{"User-Agent": lrclibUA}
	var best *lrcEntry
	q := url.Values{"artist_name": {artist}, "track_name": {title}}
	if dur > 0 {
		q.Set("duration", strconv.Itoa(int(dur+0.5)))
	}
	var e lrcEntry
	// some records hold a single line: such a stub does not stop the search for a full text
	full := func(x *lrcEntry) bool { return strings.Count(x.Synced, "\n") >= 3 || strings.Count(x.Plain, "\n") >= 3 }
	if getJSON("https://lrclib.net/api/get?"+q.Encode(), hdr, &e) == nil && (e.Synced != "" || e.Plain != "") {
		best = &e
	}
	if best == nil || !full(best) {
		var list []lrcEntry
		if getJSON("https://lrclib.net/api/search?"+url.Values{"artist_name": {artist}, "track_name": {title}}.Encode(), hdr, &list) == nil {
			score := math.Inf(1)
			for i := range list {
				x := &list[i]
				if (x.Synced == "" && x.Plain == "") || !full(x) {
					continue
				}
				s := 0.0
				if dur > 0 {
					s = math.Abs(x.Duration - dur)
				}
				if x.Synced == "" {
					s += 30 // prefer synced lyrics
				}
				if s < score {
					best, score = x, s
				}
			}
		}
	}
	if best != nil {
		if best.Synced != "" {
			if l := parseLRC(best.Synced); len(l.lines) > 0 {
				return l, nil
			}
		}
		return plainLyrics(best.Plain), nil
	}
	if id := ytID(t.URL); id != "" {
		if txt := ytmLyrics(id); txt != "" {
			return plainLyrics(txt), nil
		}
	}
	return nil, errors.New("no lyrics")
}

var lrcRe = regexp.MustCompile(`^\[(\d+):(\d+(?:\.\d+)?)\]\s*(.*)$`)

func parseLRC(s string) *lyrics {
	l := &lyrics{synced: true}
	for _, ln := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		m := lrcRe.FindStringSubmatch(strings.TrimSpace(ln))
		if m == nil {
			continue
		}
		mm, _ := strconv.Atoi(m[1])
		ss, _ := strconv.ParseFloat(m[2], 64)
		l.lines = append(l.lines, lyricLine{float64(mm)*60 + ss, m[3]})
	}
	return l
}

func plainLyrics(s string) *lyrics {
	l := &lyrics{}
	for _, ln := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if ln = strings.TrimSpace(ln); ln != "" { // plain text: blank lines are just verse breaks
			l.lines = append(l.lines, lyricLine{-1, ln})
		}
	}
	return l
}

// ytmLyrics: the lyrics tab of a YouTube Music song (plain text)
func ytmLyrics(videoID string) string {
	root, err := ytmCall("next", map[string]any{"videoId": videoID})
	if err != nil {
		return ""
	}
	id := ""
	walk(root, func(m map[string]any) {
		if b, ok := dig(m, "browseEndpoint", "browseId").(string); ok && strings.HasPrefix(b, "MPLY") && id == "" {
			id = b
		}
	})
	if id == "" {
		return ""
	}
	root, err = ytmCall("browse", map[string]any{"browseId": id})
	if err != nil {
		return ""
	}
	txt := ""
	walk(root, func(m map[string]any) {
		if r, ok := m["musicDescriptionShelfRenderer"].(map[string]any); ok && txt == "" {
			txt = runsText(r["description"])
		}
	})
	return txt
}

// current: index of the line being sung at pos (synced), or estimated by progress (plain)
func (l *lyrics) current(pos, dur float64) int {
	if len(l.lines) == 0 {
		return -1
	}
	if !l.synced {
		if dur <= 0 {
			return 0
		}
		return min(len(l.lines)-1, int(pos/dur*float64(len(l.lines))))
	}
	cur := -1
	for i, ln := range l.lines {
		if ln.at <= pos+0.25 {
			cur = i
		}
	}
	return cur
}
