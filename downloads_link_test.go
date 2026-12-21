package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// U → the phone of the fork reads the catalog, takes the files, says "received" — the
// same calls BlankCloud-mobile (pristenskiiMichail) makes in DownloadTransfer.kt
func TestDownloadsToPhone(t *testing.T) {
	m := testModel(t, "legacy", 120, 30)
	downloadRequest.Store(0)
	m.doAction("sendDownloads")
	if !strings.Contains(m.status, "no phone linked") {
		t.Fatalf("no phone: %q", m.status)
	}
	m.cfg.LinkPhone, m.cfg.LinkToken = "phone-1", "secret"
	m.doAction("sendDownloads")
	if !strings.Contains(m.status, "Download tracks on the PC first") {
		t.Fatalf("nothing downloaded: %q", m.status)
	}
	dir := t.TempDir()
	var keys []string
	for _, n := range []string{"a", "b"} {
		p := filepath.Join(dir, n+".mp3")
		os.WriteFile(p, []byte("audio "+n), 0o644)
		k, _, err := saveDesktopTrack(Track{Title: strings.ToUpper(n), Artist: "Z", URL: p, Source: "local"})
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	saveDownloadedPlaylist(&downloadBatch{name: "Mix", jobs: []*downloadJob{{savedKey: keys[1]}, {savedKey: keys[0]}}})

	// while something downloads, U waits for it
	m.enqueueDownloads([]Track{{Title: "late", URL: "https://example.invalid/late"}}, nil)
	m.doAction("sendDownloads")
	if !m.sendAfterDownload || downloadRequest.Load() != 0 {
		t.Fatal("sent while still downloading")
	}
	m.finishDownload(downloadFinishedMsg{job: m.downloads.history[0], err: errString("offline")})
	id := downloadRequest.Load()
	if m.sendAfterDownload || id == 0 {
		t.Fatal("not sent after the downloads")
	}
	st := m.mpdLinkState(t)
	if st.Transfer != id || !st.Downloads {
		t.Fatalf("link state %+v", st)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/downloads":
			linkDownloadList(w, r)
		case r.URL.Path == "/v1/downloads/received":
			linkDownloadsReceived(w, r)
		default:
			linkDownloadAudio(w, r)
		}
	}))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/v1/downloads")
	if err != nil {
		t.Fatal(err)
	}
	var cat struct {
		ID     int64 `json:"id"`
		Tracks []struct {
			ID, Name string
			Size     int64
			Track    struct {
				Title string `json:"t"`
			}
		}
		Playlists []struct {
			ID, Name string
			Tracks   []string
		}
	}
	json.NewDecoder(res.Body).Decode(&cat)
	res.Body.Close()
	if cat.ID != id || len(cat.Tracks) != 2 || len(cat.Playlists) != 1 || cat.Playlists[0].Name != "Mix" {
		t.Fatalf("catalog %+v", cat)
	}
	byTitle := map[string]string{}
	for _, f := range cat.Tracks {
		byTitle[f.Track.Title] = f.ID
		r, _ := http.Get(srv.URL + "/v1/downloads/" + f.ID)
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if int64(len(b)) != f.Size || !strings.HasPrefix(string(b), "audio ") {
			t.Fatalf("file %s: %q", f.Name, b)
		}
	}
	if p := cat.Playlists[0].Tracks; len(p) != 2 || p[0] != byTitle["B"] || p[1] != byTitle["A"] {
		t.Fatalf("playlist order %v (%v)", p, byTitle)
	}
	if r, _ := http.Get(srv.URL + "/v1/downloads/" + strings.Repeat("0", 64)); r.StatusCode != 404 {
		t.Fatalf("unknown file: %d", r.StatusCode)
	}
	r, _ := http.Post(srv.URL+"/v1/downloads/received", "application/json", strings.NewReader(`{"id":1}`))
	if r.StatusCode != 204 || downloadRequest.Load() != id {
		t.Fatal("a wrong receipt cleared the transfer")
	}
	r, _ = http.Post(srv.URL+"/v1/downloads/received", "application/json", strings.NewReader(`{"id":`+jsonInt(id)+`}`))
	if r.StatusCode != 204 || downloadRequest.Load() != 0 {
		t.Fatal("the receipt did not clear the transfer")
	}
	if c, _ := readDownloads(); c.Pending != 0 {
		t.Fatal("the catalog still waits")
	}

	// a restart keeps a waiting transfer, but only for the same phone
	m.doAction("sendDownloads")
	id = downloadRequest.Load()
	restoreDownloadRequest(m.cfg)
	if downloadRequest.Load() != id {
		t.Fatal("lost after a restart")
	}
	m.cfg.LinkPhone = "phone-2"
	restoreDownloadRequest(m.cfg)
	if downloadRequest.Load() != 0 {
		t.Fatal("another phone got the transfer")
	}
}

func jsonInt(v int64) string { b, _ := json.Marshal(v); return string(b) }

// mpdLinkState: the link state the phone would read now
func (m *model) mpdLinkState(t *testing.T) linkState {
	t.Helper()
	link.mu.Lock()
	oldCfg, oldSrv := link.cfg, link.srv
	link.cfg, link.srv = m.cfg, &http.Server{} // syncLink works only while the server is "on"
	link.mu.Unlock()
	m.syncLink(time.Now())
	link.mu.Lock()
	defer link.mu.Unlock()
	link.cfg, link.srv = oldCfg, oldSrv
	return link.state
}
