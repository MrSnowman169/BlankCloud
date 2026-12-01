package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// YouTube Music search through the same internal API music.youtube.com uses.
// No key, one request per section, clean song metadata (artist, album, length,
// album art) — far better than plain YouTube video search for music.

const ytmEndpoint = "https://music.youtube.com/youtubei/v1/search?prettyPrint=false"

var ytmFilter = map[string]string{
	"songs":   "EgWKAQIIAWoMEA4QChADEAQQCRAF",
	"albums":  "EgWKAQIYAWoMEA4QChADEAQQCRAF",
	"artists": "EgWKAQIgAWoMEA4QChADEAQQCRAF",
}

type ytmItem struct {
	title    string
	sub      []string // "artist • album • 3:44" split on •
	videoID  string
	browseID string
	thumb    string
}

func ytmSearchRaw(query, filter string) ([]ytmItem, error) {
	body, _ := json.Marshal(map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName": "WEB_REMIX", "clientVersion": "1.20241127.01.00", "hl": "en", "gl": "US"}},
		"query":  query,
		"params": ytmFilter[filter],
	})
	req, _ := http.NewRequest("POST", ytmEndpoint, bytes.NewReader(body))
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
		it.videoID, _ = dig(r, "playlistItemData", "videoId").(string)
		it.browseID, _ = dig(r, "navigationEndpoint", "browseEndpoint", "browseId").(string)
		if th, ok := dig(r, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails").([]any); ok && len(th) > 0 {
			it.thumb, _ = dig(th[len(th)-1], "url").(string)
		}
		if it.title != "" {
			out = append(out, it)
		}
	})
	return out, nil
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
		t := Track{Title: it.title, Source: "yt", URL: "https://www.youtube.com/watch?v=" + it.videoID, Cover: ytmThumb(it.thumb)}
		if len(it.sub) > 0 { // "artist • album • 3:44"
			t.Artist = it.sub[0]
			t.Duration = parseClock(it.sub[len(it.sub)-1])
		}
		if t.Cover == "" {
			t.Cover = ytThumb(it.videoID)
		}
		out = append(out, t)
	}
	return out
}

// SearchYTM: artists (2) + albums (3) on top, then songs
func SearchYTM(query string) ([]Track, error) {
	var (
		wg                     sync.WaitGroup
		songs, albums, artists []ytmItem
		errSongs               error
	)
	wg.Add(3)
	go func() { defer wg.Done(); songs, errSongs = ytmSearchRaw(query, "songs") }()
	go func() { defer wg.Done(); albums, _ = ytmSearchRaw(query, "albums") }()
	go func() { defer wg.Done(); artists, _ = ytmSearchRaw(query, "artists") }()
	wg.Wait()
	if errSongs != nil {
		return nil, errSongs
	}
	var out []Track
	for i, it := range artists {
		if i == 2 || it.browseID == "" {
			break
		}
		out = append(out, Track{Kind: "artist", Title: it.title, URL: it.browseID, Source: "yt", Cover: ytmThumb(it.thumb)})
	}
	for i, it := range albums {
		if i == 3 || it.browseID == "" {
			break
		}
		t := Track{Kind: "album", Title: it.title, URL: "https://music.youtube.com/browse/" + it.browseID, Source: "yt", Cover: ytmThumb(it.thumb)}
		if len(it.sub) > 1 { // "Album • Noize MC • 2025"
			t.Artist = it.sub[1]
		}
		out = append(out, t)
	}
	return append(out, songTracks(songs)...), nil
}

// openArtist: the artist's songs (YT Music song search, filtered to that artist)
func openArtist(name string) ([]Track, error) {
	ss, err := ytmSongs(name)
	if err != nil {
		return nil, err
	}
	low := strings.ToLower(name)
	var mine []Track
	for _, t := range ss {
		if strings.Contains(strings.ToLower(t.Artist), low) {
			mine = append(mine, t)
		}
	}
	if len(mine) >= 3 {
		return mine, nil
	}
	return ss, nil
}

// openAlbum: the album's tracks through yt-dlp
func openAlbum(t Track) ([]Track, error) {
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
		tr.Cover = t.Cover // album art for every track
		out = append(out, tr)
	}
	if len(out) == 0 {
		return nil, errors.New(T("emptyPl"))
	}
	return out, nil
}
