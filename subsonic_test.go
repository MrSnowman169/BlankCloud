package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// a tiny fake Subsonic server: the answers of the methods the browser uses
func fakeSubsonic(t *testing.T) func() {
	t.Helper()
	answers := map[string]string{
		"getPlaylists":  `{"playlists":{"playlist":[{"id":"p1","name":"Road","owner":"me","songCount":2,"coverArt":"pl-p1"}]}}`,
		"getArtists":    `{"artists":{"index":[{"name":"A","artist":[{"id":"ar1","name":"Alpha","albumCount":1}]},{"name":"B","artist":[{"id":7,"name":"Beta"}]}]}}`,
		"getArtist":     `{"artist":{"id":"ar1","name":"Alpha","album":[{"id":"al1","name":"First","artist":"Alpha","year":2020,"coverArt":"al-al1"}]}}`,
		"getAlbum":      `{"album":{"id":"al1","name":"First","artist":"Alpha","year":2020,"coverArt":"al-al1","song":[{"id":"s1","title":"One","artist":"Alpha","duration":61},{"id":"s2","title":"Two","artist":"Alpha","duration":62}]}}`,
		"getPlaylist":   `{"playlist":{"id":"p1","name":"Road","owner":"me","entry":[{"id":"s2","title":"Two","artist":"Alpha"}]}}`,
		"getAlbumList2": `{"albumList2":{"album":[{"id":"al1","name":"First","artist":"Alpha"}]}}`,
		"search3":       `{"searchResult3":{"artist":[{"id":"ar1","name":"Alpha"}],"album":[{"id":"al1","name":"First","artist":"Alpha"}],"song":[{"id":"s1","title":"One"}]}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimPrefix(r.URL.Path, "/rest/")
		if r.URL.Query().Get("u") != "u" || r.URL.Query().Get("t") == "" {
			w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"auth"}}}`))
			return
		}
		body, ok := answers[method]
		if !ok {
			w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":0,"message":"unknown ` + method + `"}}}`))
			return
		}
		w.Write([]byte(`{"subsonic-response":{"status":"ok",` + body[1:] + `}`))
	}))
	old := subsonic
	subsonic = SubsonicConf{URL: srv.URL, User: "u", Salt: "s", Token: "t"}
	return func() { subsonic = old; srv.Close() }
}

func TestSubsonicHome(t *testing.T) {
	defer fakeSubsonic(t)()
	p, err := subsonicHome()
	if err != nil {
		t.Fatal(err)
	}
	var kinds, urls []string
	for _, tr := range p.Tracks {
		kinds = append(kinds, tr.Kind)
		urls = append(urls, tr.URL)
	}
	got := strings.Join(kinds, ",")
	if got != "head,playlist,head,list,list,playlist,head,artist,artist" {
		t.Fatalf("rows: %s", got)
	}
	if urls[1] != "subsonic:playlist:p1" || urls[7] != "subsonic:artist:ar1" || urls[8] != "subsonic:artist:7" {
		t.Fatalf("urls: %v", urls)
	}
	for _, tr := range p.Tracks {
		if tr.Kind != "head" && !isSubRow(tr) {
			t.Errorf("row %q does not open", tr.Title)
		}
	}
}

func TestSubsonicOpen(t *testing.T) {
	defer fakeSubsonic(t)()
	cases := []struct {
		url   string
		play  bool
		kind  string
		first string // Kind / URL of the first row
	}{
		{"subsonic:artist:ar1", false, "artist", "head"},
		{"subsonic:album:al1", true, "album", "subsonic:s1"},
		{"subsonic:playlist:p1", true, "playlist", "subsonic:s2"},
		{"subsonic:albums", false, "", "subsonic:album:al1"},
		{"subsonic:newest", false, "", "subsonic:album:al1"},
	}
	for _, c := range cases {
		p, play, err := openSubsonic(Track{Kind: "album", URL: c.url, Source: "sub", Title: "x"})
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		if play != c.play || p.Kind != c.kind || len(p.Tracks) == 0 {
			t.Fatalf("%s: play=%v kind=%q rows=%d", c.url, play, p.Kind, len(p.Tracks))
		}
		f := p.Tracks[0].URL
		if p.Tracks[0].Kind == "head" {
			f = "head"
		}
		if f != c.first {
			t.Errorf("%s: first row %q, want %q", c.url, f, c.first)
		}
	}
	p, _, _ := openSubsonic(Track{URL: "subsonic:album:al1", Source: "sub"})
	if p.Name != "Alpha — First" || p.Cover != "subsonic:cover:al-al1" || p.Info != "2020" || p.Tracks[0].Duration != 61 {
		t.Errorf("album: %+v", p)
	}
}

func TestSubsonicSearchRows(t *testing.T) {
	defer fakeSubsonic(t)()
	ts, err := SearchSubsonic("alpha", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 3 || ts[0].Kind != "artist" || ts[1].Kind != "album" || ts[2].Kind != "" {
		t.Fatalf("%+v", ts)
	}
}
