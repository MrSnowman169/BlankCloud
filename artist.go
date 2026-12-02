package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Artist pages, albums and playlists through the YouTube Music browse API.
// An artist page is shown as a list with section rows: top songs, albums,
// singles & EPs, playlists, "featured on" and similar artists.

func artistRow(name, id, thumb string) Track {
	return Track{Kind: "artist", Title: name, URL: id, Source: "yt", Cover: ytmThumb(thumb)}
}

func albumRow(title, id, thumb, artist string) Track {
	return Track{Kind: "album", Title: title, Artist: artist, URL: "https://music.youtube.com/browse/" + id, Source: "yt", Cover: ytmThumb(thumb)}
}

// playlistRow takes a browse id (VLPL…) or a bare list id (PL… / OLAK… / RDCLAK…)
func playlistRow(title, id, thumb string) Track {
	return Track{Kind: "playlist", Title: title, URL: "https://music.youtube.com/playlist?list=" + strings.TrimPrefix(id, "VL"), Source: "yt", Cover: ytmThumb(thumb)}
}

func headRow(title string) Track { return Track{Kind: "head", Title: title} }

// ---------- artist page ----------

type artistPage struct {
	name, id string
	thumb    string // wide banner of the artist (an avatar from the search is better)
	info     string
	rows     []Track // ready list with section rows
	albums   []Track // full discography, newest first
	singles  []Track
}

// twoRow parses a carousel / grid card (album, single, playlist, artist)
type twoRow struct {
	title, sub, id, thumb string
}

func twoRows(v any) []twoRow {
	var out []twoRow
	walk(v, func(m map[string]any) {
		r, ok := m["musicTwoRowItemRenderer"].(map[string]any)
		if !ok {
			return
		}
		x := twoRow{title: runsText(dig(r, "title"))}
		x.sub = runsText(dig(r, "subtitle"))
		x.id, _ = dig(r, "navigationEndpoint", "browseEndpoint", "browseId").(string)
		if th, ok := dig(r, "thumbnailRenderer", "musicThumbnailRenderer", "thumbnail", "thumbnails").([]any); ok && len(th) > 0 {
			x.thumb, _ = dig(th[len(th)-1], "url").(string)
		}
		if x.title != "" && x.id != "" {
			out = append(out, x)
		}
	})
	return out
}

func runsText(v any) string {
	runs, _ := dig(v, "runs").([]any)
	var sb strings.Builder
	for _, r := range runs {
		s, _ := dig(r, "text").(string)
		sb.WriteString(s)
	}
	return strings.TrimSpace(sb.String())
}

var yearRe = regexp.MustCompile(`(?:19|20)\d\d`)

func yearOf(s string) int {
	y, _ := strconv.Atoi(yearRe.FindString(s))
	return y
}

// releaseInfo: "Album • 2025" → "2025", "EP • 2025" → "EP · 2025"
func releaseInfo(sub string) string {
	parts := strings.Split(sub, "•")
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && p != "Album" && p != "Single" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " · ")
}

type shelf struct {
	title      string
	songs      []ytmItem
	cards      []twoRow
	moreID     string // full list (discography grid or "all songs" playlist)
	moreParams string
}

func fetchArtist(id string) (*artistPage, error) {
	root, err := ytmCall("browse", map[string]any{"browseId": id})
	if err != nil {
		return nil, err
	}
	p := &artistPage{id: id}
	p.name = runsText(dig(root, "header", "musicImmersiveHeaderRenderer", "title"))
	if p.name == "" {
		p.name = runsText(dig(root, "header", "musicVisualHeaderRenderer", "title"))
	}
	for _, hk := range []string{"musicImmersiveHeaderRenderer", "musicVisualHeaderRenderer"} {
		h := dig(root, "header", hk)
		if th, ok := dig(h, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails").([]any); ok && len(th) > 0 && p.thumb == "" {
			p.thumb, _ = dig(th[0], "url").(string) // the smallest is plenty for a header picture
		}
		if subs := runsText(dig(h, "subscriptionButton", "subscribeButtonRenderer", "subscriberCountText")); subs != "" && p.info == "" {
			p.info = Tf("subs", subs)
		}
	}
	var shelves []*shelf
	walk(root, func(m map[string]any) {
		if r, ok := m["musicShelfRenderer"].(map[string]any); ok {
			s := &shelf{title: runsText(r["title"]), songs: ytmListItems(r["contents"])}
			runs, _ := dig(r, "title", "runs").([]any)
			if len(runs) > 0 {
				s.moreID, _ = dig(runs[0], "navigationEndpoint", "browseEndpoint", "browseId").(string)
			}
			shelves = append(shelves, s)
		}
		if r, ok := m["musicCarouselShelfRenderer"].(map[string]any); ok {
			h := dig(r, "header", "musicCarouselShelfBasicHeaderRenderer")
			s := &shelf{title: runsText(dig(h, "title")), cards: twoRows(r["contents"])}
			be := dig(h, "moreContentButton", "buttonRenderer", "navigationEndpoint", "browseEndpoint")
			s.moreID, _ = dig(be, "browseId").(string)
			s.moreParams, _ = dig(be, "params").(string)
			shelves = append(shelves, s)
		}
	})
	if len(shelves) == 0 {
		return nil, errors.New(T("noArtist"))
	}

	// albums and singles carousels hold ~10 cards; the discography grid has them all
	var wg sync.WaitGroup
	// the page itself only has a wide banner: the square avatar comes from the artist search
	wg.Add(1)
	go func() {
		defer wg.Done()
		if items, err := ytmSearchRaw(p.name, "artists"); err == nil {
			for _, it := range items {
				if it.browseID == id && it.thumb != "" {
					p.thumb = ytmThumb(it.thumb)
					return
				}
			}
		}
	}()
	for _, s := range shelves {
		low := strings.ToLower(s.title)
		if (low == "albums" || strings.HasPrefix(low, "singles")) && strings.HasPrefix(s.moreID, "MPAD") {
			wg.Add(1)
			go func(s *shelf) {
				defer wg.Done()
				if r, err := ytmCall("browse", map[string]any{"browseId": s.moreID, "params": s.moreParams}); err == nil {
					if all := twoRows(r); len(all) > len(s.cards) {
						s.cards = all
					}
				}
			}(s)
		}
	}
	wg.Wait()

	sections := map[string][]Track{}
	for _, s := range shelves {
		low := strings.ToLower(s.title)
		switch {
		case low == "top songs" || low == "songs":
			var ts []Track
			for _, t := range songTracks(s.songs) {
				if t.Artist == "" {
					t.Artist = p.name
				}
				ts = append(ts, t)
			}
			if strings.HasPrefix(s.moreID, "VL") {
				all := playlistRow(T("allSongs"), s.moreID, "")
				all.Artist = p.name
				ts = append(ts, all)
			}
			sections["songs"] = ts
		case low == "albums" || strings.HasPrefix(low, "singles"):
			var ts []Track
			for _, c := range s.cards {
				t := albumRow(c.title, c.id, c.thumb, p.name)
				t.Info = releaseInfo(c.sub)
				ts = append(ts, t)
			}
			if low == "albums" {
				p.albums = ts
				sections["albums"] = ts
			} else {
				p.singles = ts
				sections["singles"] = ts
			}
		case strings.HasPrefix(low, "playlists") || strings.HasPrefix(low, "featured on"):
			key := "playlists"
			if strings.HasPrefix(low, "featured") {
				key = "featured"
			}
			for _, c := range s.cards {
				if !strings.HasPrefix(c.id, "VL") {
					continue
				}
				t := playlistRow(c.title, c.id, c.thumb)
				if parts := strings.Split(c.sub, "•"); len(parts) > 1 { // "Playlist • Noize MC • 1.7M views"
					t.Artist = strings.TrimSpace(parts[1])
				}
				sections[key] = append(sections[key], t)
			}
		case strings.HasPrefix(low, "fans might") || strings.HasPrefix(low, "similar"):
			for _, c := range s.cards {
				if strings.HasPrefix(c.id, "UC") {
					sections["similar"] = append(sections["similar"], artistRow(c.title, c.id, c.thumb))
				}
			}
		}
	}
	for _, sec := range []struct{ key, head string }{
		{"songs", "secSongs"}, {"albums", "secAlbums"}, {"singles", "secSingles"},
		{"playlists", "secPlaylists"}, {"featured", "secFeatured"}, {"similar", "secSimilar"},
	} {
		if ts := sections[sec.key]; len(ts) > 0 {
			p.rows = append(p.rows, headRow(T(sec.head)))
			p.rows = append(p.rows, ts...)
		}
	}
	if len(p.rows) == 0 {
		return nil, errors.New(T("noArtist"))
	}
	return p, nil
}

// mainArtist: "Noize MC, Монеточка & X feat. Y" → "Noize MC"
func mainArtist(name string) string {
	low := strings.ToLower(name)
	cut := len(name)
	for _, sep := range []string{",", " & ", " feat", " ft.", " x ", " и ", " and "} {
		if i := strings.Index(low, sep); i > 0 && i < cut {
			cut = i
		}
	}
	return strings.TrimSpace(name[:cut])
}

func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// findArtist looks an artist up by name on YouTube Music
func findArtist(name string) (id, title string, err error) {
	items, err := ytmSearchRaw(name, "artists")
	if err != nil {
		return "", "", err
	}
	want := normName(name)
	for _, it := range items {
		if strings.HasPrefix(it.browseID, "UC") && normName(it.title) == want {
			return it.browseID, it.title, nil
		}
	}
	for _, it := range items {
		if strings.HasPrefix(it.browseID, "UC") {
			return it.browseID, it.title, nil
		}
	}
	return "", "", errors.New(T("noArtist"))
}

// artistOf: artist page id for a track (stored id, or a search by its first artist)
func artistOf(t Track) (string, error) {
	if strings.HasPrefix(t.AID, "UC") {
		return t.AID, nil
	}
	name := mainArtist(t.Artist)
	if name == "" {
		return "", errors.New(T("noArtist"))
	}
	id, _, err := findArtist(name)
	return id, err
}

// ---------- albums / playlists ----------

func browseID(t Track) string {
	if i := strings.Index(t.URL, "/browse/"); i >= 0 {
		return t.URL[i+len("/browse/"):]
	}
	if m := listRe.FindStringSubmatch(t.URL); m != nil {
		return "VL" + m[1]
	}
	return ""
}

// listHead: what the header of an opened album / playlist shows
type listHead struct{ cover, info string }

// browseTracks reads an album / playlist page; more = the list continues on further pages
func browseTracks(id string, def Track) (ts []Track, head listHead, more bool, err error) {
	root, err := ytmCall("browse", map[string]any{"browseId": id})
	if err != nil {
		return nil, head, false, err
	}
	cover := ""
	walk(root, func(m map[string]any) {
		if r, ok := m["musicResponsiveHeaderRenderer"].(map[string]any); ok && cover == "" {
			if th, ok := dig(r, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails").([]any); ok && len(th) > 0 {
				cover, _ = dig(th[len(th)-1], "url").(string)
			}
			if def.Artist == "" {
				def.Artist = runsText(r["straplineTextOne"])
			}
			var parts []string
			for _, k := range []string{"straplineTextOne", "subtitle", "secondSubtitle"} {
				for _, p := range strings.Split(runsText(r[k]), "•") {
					if p = strings.TrimSpace(p); p != "" && p != "Album" && p != "Playlist" {
						parts = append(parts, p)
					}
				}
			}
			head.info = strings.Join(parts, " · ")
		}
		if _, ok := m["continuationItemRenderer"]; ok {
			more = true
		}
		if _, ok := m["nextContinuationData"]; ok {
			more = true
		}
	})
	cover = ytmThumb(cover)
	head.cover = cover
	for _, it := range ytmListItems(root) {
		if it.videoID == "" {
			continue
		}
		t := Track{Title: it.title, Source: "yt", URL: "https://www.youtube.com/watch?v=" + it.videoID, AID: it.artistID, Duration: parseClock(it.dur)}
		if len(it.sub) > 0 {
			t.Artist = it.sub[0]
		}
		if t.Artist == "" {
			t.Artist = def.Artist
		}
		switch {
		case def.Kind == "album" && def.Cover != "":
			t.Cover = def.Cover
		case def.Kind == "album" && cover != "":
			t.Cover = cover
		case it.thumb != "":
			t.Cover = ytmThumb(it.thumb)
		default:
			t.Cover = ytThumb(it.videoID)
		}
		ts = append(ts, t)
	}
	return ts, head, more, nil
}

// openList: an album or playlist row as a list with its header
// (browse API, yt-dlp as a fallback / for long playlists)
func openList(t Track) (*Playlist, error) {
	p := &Playlist{Name: listTitle(t), Kind: t.Kind, Cover: t.Cover}
	if id := browseID(t); id != "" {
		ts, head, more, err := browseTracks(id, t)
		if head.cover != "" {
			p.Cover = head.cover
		}
		p.Info = head.info
		if err == nil && len(ts) > 0 && more { // long playlist: the whole list if yt-dlp can read it
			if all, err := ytdlpList(t); err == nil && len(all) > len(ts) {
				ts = all
			}
		}
		if len(ts) > 0 {
			p.Tracks = ts
			return p, nil
		}
	}
	ts, err := ytdlpList(t)
	p.Tracks = ts
	return p, err
}

func ytdlpList(t Track) ([]Track, error) {
	_, es, err := ytdlp(t.URL)
	if err != nil {
		return nil, err
	}
	var out []Track
	for _, e := range es {
		tr := entryToTrack(e, "yt")
		if tr.Artist == "" {
			tr.Artist = t.Artist
		}
		if t.Kind == "album" && t.Cover != "" {
			tr.Cover = t.Cover // album art for every track
		}
		out = append(out, tr)
	}
	if len(out) == 0 {
		return nil, errors.New(T("emptyPl"))
	}
	return out, nil
}

// ---------- "noize mc latest album" ----------

var latestRe = regexp.MustCompile(`(?i)(?:latest|last|newest|new)\s+(?:album|lp)|(?:последн|нов|свеж|останн)\p{L}*\s+(?:альбом|релиз|реліз)\p{L}*|(?:альбом|релиз|реліз)\p{L}*\s+(?:последн|нов|свеж|останн)\p{L}*`)

// latestQuery splits "noize mc последний альбом" into the artist and the phrase
// (ok=false: not such a query)
func latestQuery(q string) (name, phrase string, ok bool) {
	phrase = latestRe.FindString(q)
	if phrase == "" {
		return "", "", false
	}
	name = strings.Join(strings.Fields(latestRe.ReplaceAllString(q, " ")), " ")
	return name, phrase, name != ""
}

// titled: a release literally named like the phrase (Noize MC has albums
// "Последний альбом" and "Новый альбом" — those win over the newest one)
func titled(p *artistPage, phrase string) (Track, bool) {
	want := normName(phrase)
	for _, t := range append(append([]Track(nil), p.albums...), p.singles...) {
		if normName(t.Title) == want {
			return t, true
		}
	}
	return Track{}, false
}

// newest release: the latest album, a single / EP when the artist has no albums
func newest(p *artistPage) (Track, bool) {
	for _, list := range [][]Track{p.albums, p.singles} {
		best, by := -1, -1
		for i, t := range list {
			if y := yearOf(t.Info); y > by {
				best, by = i, y
			}
		}
		if best >= 0 {
			return list[best], true
		}
	}
	return Track{}, false
}

func (p *artistPage) playlist() *Playlist {
	return &Playlist{Name: p.name + " · " + T("kindArtist"), Tracks: p.rows, Cover: p.thumb, Info: p.info, Kind: "artist"}
}

// listTitle: name shown for an opened album / playlist
func listTitle(t Track) string {
	if t.Artist != "" && t.Kind == "album" {
		return t.Artist + " — " + t.Title
	}
	return t.Title
}
