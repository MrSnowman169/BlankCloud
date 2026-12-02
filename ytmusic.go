package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// YouTube Music search through the same internal API music.youtube.com uses.
// No key, one request per section, clean song metadata (artist, album, length,
// album art) — far better than plain YouTube video search for music.

var ytmFilter = map[string]string{
	"songs":     "EgWKAQIIAWoMEA4QChADEAQQCRAF",
	"albums":    "EgWKAQIYAWoMEA4QChADEAQQCRAF",
	"artists":   "EgWKAQIgAWoMEA4QChADEAQQCRAF",
	"playlists": "EgeKAQQoAEABagwQDhAKEAMQBBAJEAU=", // community playlists (made by people)
	"featured":  "EgeKAQQoADgBagwQDhAKEAMQBBAJEAU=", // playlists made by YouTube Music
}

type ytmItem struct {
	title    string
	sub      []string // "artist • album • 3:44" split on •
	videoID  string
	browseID string
	thumb    string
	artistID string // UC… of the first linked artist
	dur      string // album / playlist rows keep the length in a fixed column
}

func ytmSearchRaw(query, filter string) ([]ytmItem, error) {
	root, err := ytmCall("search", map[string]any{"query": query, "params": ytmFilter[filter]})
	if err != nil {
		return nil, err
	}
	return ytmListItems(root), nil
}

// ytmCall posts to the YouTube Music internal API (search / browse)
func ytmCall(endpoint string, args map[string]any) (any, error) {
	args["context"] = map[string]any{"client": map[string]any{
		"clientName": "WEB_REMIX", "clientVersion": "1.20241127.01.00", "hl": "en", "gl": "US"}}
	body, _ := json.Marshal(args)
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	req, _ := http.NewRequest("POST", "https://music.youtube.com/youtubei/v1/"+endpoint+sep+"prettyPrint=false", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Origin", "https://music.youtube.com")
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("YouTube Music HTTP " + strconv.Itoa(resp.StatusCode))
	}
	var root any
	if err := json.NewDecoder(resp.Body).Decode(&root); err != nil {
		return nil, err
	}
	return root, nil
}

// ytmListItems collects every list row (songs, albums, artists, playlists, album tracks)
func ytmListItems(root any) []ytmItem {
	var out []ytmItem
	walk(root, func(m map[string]any) {
		r, ok := m["musicResponsiveListItemRenderer"].(map[string]any)
		if !ok {
			return
		}
		cols, _ := r["flexColumns"].([]any)
		it := ytmItem{title: colText(cols, 0)}
		for _, p := range strings.Split(colText(cols, 1), "•") {
			if p = strings.TrimSpace(p); p != "" {
				it.sub = append(it.sub, p)
			}
		}
		// the first artist link of the subtitle → artist page without an extra search
		if len(cols) > 1 {
			runs, _ := dig(cols[1], "musicResponsiveListItemFlexColumnRenderer", "text", "runs").([]any)
			for _, run := range runs {
				if id, _ := dig(run, "navigationEndpoint", "browseEndpoint", "browseId").(string); strings.HasPrefix(id, "UC") {
					it.artistID = id
					break
				}
			}
		}
		if fx, ok := r["fixedColumns"].([]any); ok && len(fx) > 0 {
			runs, _ := dig(fx[0], "musicResponsiveListItemFixedColumnRenderer", "text", "runs").([]any)
			for _, run := range runs {
				s, _ := dig(run, "text").(string)
				it.dur += s
			}
		}
		it.videoID, _ = dig(r, "playlistItemData", "videoId").(string)
		it.browseID, _ = dig(r, "navigationEndpoint", "browseEndpoint", "browseId").(string)
		if th, ok := dig(r, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails").([]any); ok && len(th) > 0 {
			it.thumb, _ = dig(th[len(th)-1], "url").(string)
		}
		if it.title != "" {
			out = append(out, it)
		}
	})
	return out
}

// walk visits every JSON object in document order
func walk(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, c := range t {
			walk(c, fn)
		}
	case []any:
		for _, c := range t {
			walk(c, fn)
		}
	}
}

func dig(v any, keys ...string) any {
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func colText(cols []any, i int) string {
	if i >= len(cols) {
		return ""
	}
	runs, _ := dig(cols[i], "musicResponsiveListItemFlexColumnRenderer", "text", "runs").([]any)
	var sb strings.Builder
	for _, r := range runs {
		s, _ := dig(r, "text").(string)
		sb.WriteString(s)
	}
	return strings.TrimSpace(sb.String())
}

var ytmSizeRe = regexp.MustCompile(`=w\d+-h\d+`)

// album art comes as a tiny 60px thumbnail; ask for 300px
func ytmThumb(u string) string { return ytmSizeRe.ReplaceAllString(u, "=w300-h300") }

func parseClock(s string) int {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	n := 0
	for _, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil {
			return 0
		}
		n = n*60 + v
	}
	return n
}

func ytmSongs(query string) ([]Track, error) {
	items, err := ytmSearchRaw(query, "songs")
	if err != nil {
		return nil, err
	}
	return songTracks(items), nil
}

func songTracks(items []ytmItem) []Track {
	var out []Track
	for _, it := range items {
		if it.videoID == "" {
			continue
		}
		t := Track{Title: it.title, Source: "yt", URL: "https://www.youtube.com/watch?v=" + it.videoID, Cover: ytmThumb(it.thumb), AID: it.artistID}
		if len(it.sub) > 0 { // "artist • album • 3:44"
			t.Artist = it.sub[0]
			t.Duration = parseClock(it.sub[len(it.sub)-1])
		}
		if it.dur != "" {
			t.Duration = parseClock(it.dur)
		}
		if t.Cover == "" {
			t.Cover = ytThumb(it.videoID)
		}
		out = append(out, t)
	}
	return out
}

// ytmSongPages: up to n songs (n < 0: two pages); more = token of the next page
func ytmSongPages(query string, n int) (items []ytmItem, more string, err error) {
	root, err := ytmCall("search", map[string]any{"query": query, "params": ytmFilter["songs"]})
	if err != nil {
		return nil, "", err
	}
	items, more = ytmListItems(root), ytmNext(root)
	want := n
	if n < 0 {
		want = 40
	}
	for len(items) < want && more != "" {
		var page []ytmItem
		if page, more, err = ytmSongsMore(more); err != nil {
			break
		}
		items = append(items, page...)
	}
	if n > 0 && len(items) > n {
		items = items[:n]
	}
	return items, more, nil
}

// ytmSongsMore reads the next page of a song search
func ytmSongsMore(token string) ([]ytmItem, string, error) {
	t := url.QueryEscape(token)
	root, err := ytmCall("search?ctoken="+t+"&continuation="+t+"&type=next", map[string]any{})
	if err != nil {
		return nil, "", err
	}
	return ytmListItems(root), ytmNext(root), nil
}

func ytmNext(root any) string {
	tok := ""
	walk(root, func(m map[string]any) {
		if c, ok := dig(m, "nextContinuationData", "continuation").(string); ok && tok == "" {
			tok = c
		}
	})
	return tok
}

// SearchYTM: artists (2) + albums (3) + playlists (3) on top, then n songs
// (n < 0 = "all": a first batch, the rest page by page through the returned token)
func SearchYTM(query string, n int) ([]Track, string, error) {
	var (
		wg                                sync.WaitGroup
		songs, albums, artists, playlists []ytmItem
		errSongs                          error
		more                              string
	)
	wg.Add(4)
	go func() { defer wg.Done(); songs, more, errSongs = ytmSongPages(query, n) }()
	go func() { defer wg.Done(); albums, _ = ytmSearchRaw(query, "albums") }()
	go func() { defer wg.Done(); artists, _ = ytmSearchRaw(query, "artists") }()
	go func() { defer wg.Done(); playlists, _ = ytmSearchRaw(query, "playlists") }()
	wg.Wait()
	if errSongs != nil {
		return nil, "", errSongs
	}
	var out []Track
	for i, it := range artists {
		if i == 2 || it.browseID == "" {
			break
		}
		out = append(out, artistRow(it.title, it.browseID, it.thumb))
	}
	for i, it := range albums {
		if i == 3 || it.browseID == "" {
			break
		}
		t := albumRow(it.title, it.browseID, it.thumb, "")
		if len(it.sub) > 1 { // "Album • Noize MC • 2025"
			t.Artist = it.sub[1]
		}
		if len(it.sub) > 2 {
			t.Info = it.sub[len(it.sub)-1]
		}
		out = append(out, t)
	}
	for i, it := range playlists {
		if i == 3 || it.browseID == "" {
			break
		}
		t := playlistRow(it.title, it.browseID, it.thumb)
		if len(it.sub) > 0 { // "Author • 4.8M views"
			t.Artist = it.sub[0]
		}
		out = append(out, t)
	}
	return append(out, songTracks(songs)...), more, nil
}
