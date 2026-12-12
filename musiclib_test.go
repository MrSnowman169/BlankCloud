package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchMusicLibrary(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Korn/1994 - Korn/01 - Blind.flac", "x")
	write("Korn/1994 - Korn/02 - Ball Tongue.flac", "x")
	write("Кино/Группа крови/Kino - Gruppa krovi.flac", "x")
	write("Кино/Группа крови/image.cue", testCue)
	write("Кино/Группа крови/cover.jpg", "x")
	write(".Trash/Korn - Blind.mp3", "x")
	cfg := &Config{MusicDirs: []string{root}}
	musicIndex.key = ""

	got := func(q string) []string {
		ts, err := searchMusicLibrary(cfg, q, 0)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range ts {
			out = append(out, x.Title)
		}
		return out
	}
	if r := got("korn blind"); len(r) != 1 || r[0] != "Blind" {
		t.Errorf("korn blind → %q", r)
	}
	if r := got("korn"); len(r) != 2 {
		t.Errorf("korn → %q (the hidden .Trash folder must be skipped)", r)
	}
	if r := got("война"); len(r) != 1 || r[0] != "Война" {
		t.Errorf("a CUE track by its title → %q", r)
	}
	if r := got("кино"); len(r) != 3 {
		t.Errorf("кино → %q (three sheet tracks, not the image)", r)
	}
	if r := got("nothing here"); len(r) != 0 {
		t.Errorf("no match → %q", r)
	}

	cfg.MusicDirs = []string{filepath.Join(root, "missing")}
	if _, err := searchMusicLibrary(cfg, "x", 0); err == nil {
		t.Error("a missing music folder gives no error")
	}
}

func TestSubsonic(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("u") != "me" || q.Get("t") == "" || q.Get("s") == "" || q.Get("p") != "" {
			json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "failed", "error": map[string]any{"code": 40, "message": "Wrong username or password"}}})
			return
		}
		switch r.URL.Path {
		case "/rest/ping":
			json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "ok"}})
		case "/rest/search3":
			gotQuery = q.Get("query")
			json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "ok",
				"searchResult3": map[string]any{"song": []map[string]any{
					{"id": "s1", "title": "Blind", "artist": "Korn", "duration": 259, "coverArt": "al-7"},
					{"id": "d1", "title": "a folder", "isDir": true},
				}}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := SubsonicConf{URL: srv.URL + "/", User: "me"}
	s.Salt, s.Token = subsonicToken("secret")
	if len(s.Salt) != 16 || len(s.Token) != 32 || strings.Contains(s.Token, "secret") {
		t.Fatalf("token %q salt %q", s.Token, s.Salt)
	}
	useSubsonic(s)
	defer useSubsonic(SubsonicConf{})

	ts, err := SearchSubsonic("korn blind", 30)
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery != "korn blind" || len(ts) != 1 || ts[0].Title != "Blind" || ts[0].Source != "sub" || ts[0].URL != "subsonic:s1" {
		t.Fatalf("search: %q %+v", gotQuery, ts)
	}
	if u := ts[0].PlayURL(); !strings.HasPrefix(u, srv.URL+"/rest/stream?") || !strings.Contains(u, "id=s1") {
		t.Errorf("PlayURL = %q", u)
	}
	if u := subsonicResolve(ts[0].Cover); !strings.Contains(u, "/rest/getCoverArt?") || !strings.Contains(u, "id=al-7") {
		t.Errorf("cover = %q", u)
	}
	if _, err := subsonic.call("ping", nil); err != nil {
		t.Errorf("ping: %v", err)
	}
	bad := s
	bad.User = "someone"
	if _, err := bad.call("ping", nil); err == nil || !strings.Contains(err.Error(), "Wrong username") {
		t.Errorf("a wrong login: %v", err)
	}
}
