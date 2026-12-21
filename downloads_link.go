package main

// Downloads to the phone over Wi-Fi (U), from the pristenskiiMichail fork. The PC does not
// push anything: U marks a transfer as waiting (its id in the link state, "transfer");
// the phone app of the fork (pristenskiiMichail/BlankCloud-mobile) sees it, reads the
// catalog, fetches the files it does not have yet and says "received", which clears it.
//
//   GET  /v1/downloads            {"id": <transfer>, "tracks": [...], "playlists": [...]}
//   GET  /v1/downloads/<sha256>   one audio file (ranges work)
//   POST /v1/downloads/received   {"id": <transfer>}
//
// All three go through linkAuth like the rest of the link: only the paired phone.

import (
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// downloadRequest: the transfer the phone should take, 0 = none. Mirrors the
// catalog's Pending while it is meant for the phone paired now.
var downloadRequest atomic.Int64

// downloadRecipient: which pairing a transfer belongs to (a new phone does not get it)
func downloadRecipient(cfg *Config) string {
	return downloadID(cfg.LinkToken + "\x00" + cfg.LinkPhone)
}

func restoreDownloadRequest(cfg *Config) {
	downloadsMu.Lock()
	defer downloadsMu.Unlock()
	downloadRequest.Store(0)
	if catalog, err := readDownloads(); err == nil && cfg.LinkPhone != "" && catalog.PendingFor == downloadRecipient(cfg) {
		downloadRequest.Store(catalog.Pending)
	}
}

// sendDownloads (U): everything downloaded goes to the phone the next time it is on the
// link. While downloads still run, it waits for them first.
func (m *model) sendDownloads() {
	if m.cfg.LinkPhone == "" {
		m.setStatus(errMsg(T("link.noPhone")))
		return
	}
	if m.downloads.working() {
		m.sendAfterDownload = true
		m.setStatus(okMsg(T("dl.afterDownload")))
		return
	}
	downloadsMu.Lock()
	defer downloadsMu.Unlock()
	catalog, err := readDownloads()
	if err != nil {
		m.setStatus(errMsg(err.Error()))
		return
	}
	hasFiles := false
	for _, track := range catalog.Tracks {
		if track.exists() {
			hasFiles = true
			break
		}
	}
	if !hasFiles {
		m.setStatus(errMsg(T("dl.empty")))
		return
	}
	catalog.Pending = max(time.Now().UnixMilli(), catalog.Pending+1)
	catalog.PendingFor = downloadRecipient(m.cfg)
	if err := writeDownloads(catalog); err != nil {
		m.setStatus(errMsg(err.Error()))
		return
	}
	downloadRequest.Store(catalog.Pending)
	m.setStatus(okMsg(T("dl.queued")))
}

// linkDownloadList: the catalog — each file once (by its checksum), the playlists whose
// every track is there, in their order
func linkDownloadList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	downloadsMu.Lock()
	catalog, err := readDownloads()
	downloadsMu.Unlock()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	tracks := make([]savedAudio, 0, len(catalog.Tracks))
	byKey := make(map[string]string)
	seen := make(map[string]bool)
	keys := make([]string, 0, len(catalog.Tracks))
	for key := range catalog.Tracks {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		track := catalog.Tracks[key]
		if !track.exists() {
			continue
		}
		byKey[key] = track.ID
		if !seen[track.ID] {
			tracks = append(tracks, track)
			seen[track.ID] = true
		}
	}
	lists := make([]savedList, 0, len(catalog.Lists))
	for _, list := range catalog.Lists {
		ids := make([]string, 0, len(list.Tracks))
		for _, key := range list.Tracks {
			if id := byKey[key]; id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) == len(list.Tracks) && len(ids) > 0 {
			list.Tracks = ids
			lists = append(lists, list)
		}
	}
	sort.Slice(tracks, func(i, j int) bool { return tracks[i].ID < tracks[j].ID })
	sort.Slice(lists, func(i, j int) bool { return lists[i].ID < lists[j].ID })
	pending := int64(0)
	if downloadRequest.Load() == catalog.Pending {
		pending = catalog.Pending
	}
	linkJSON(w, http.StatusOK, map[string]any{"id": pending, "tracks": tracks, "playlists": lists})
}

// linkDownloadAudio serves one file by its checksum
func linkDownloadAudio(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/downloads/")
	downloadsMu.Lock()
	catalog, err := readDownloads()
	downloadsMu.Unlock()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	for _, track := range catalog.Tracks {
		if track.ID != id || !track.exists() {
			continue
		}
		file, err := os.Open(track.path())
		if err != nil {
			continue
		}
		defer file.Close()
		stat, err := file.Stat()
		if err != nil || stat.Size() != track.Size {
			continue
		}
		http.ServeContent(w, r, track.Name, stat.ModTime(), file)
		return
	}
	http.NotFound(w, r)
}

// linkDownloadsReceived: the phone has everything of this transfer
func linkDownloadsReceived(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var receipt struct {
		ID int64 `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&receipt) != nil || receipt.ID <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	downloadsMu.Lock()
	defer downloadsMu.Unlock()
	catalog, err := readDownloads()
	if err == nil && catalog.Pending == receipt.ID && downloadRequest.Load() == receipt.ID {
		catalog.Pending, catalog.PendingFor = 0, ""
		if err = writeDownloads(catalog); err == nil {
			downloadRequest.Store(0)
		}
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
