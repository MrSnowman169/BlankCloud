package main

// Downloads (2.20, from the pristenskiiMichail fork): tracks and whole playlists saved as
// audio files into <data>/Downloads, listed in downloads.json. A track is known by its
// address (or its search words), so it is never saved twice.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

type savedAudio struct {
	ID    string `json:"id"` // sha256 of the file
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Track Track  `json:"track"`
}

type savedList struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Tracks []string `json:"tracks"` // download keys, in the playlist's order
}

type downloadCatalog struct {
	Tracks     map[string]savedAudio `json:"tracks"` // download key → file
	Lists      map[string]savedList  `json:"lists"`
	Pending    int64                 `json:"pending"`              // the transfer waiting for the phone (downloads_link.go)
	PendingFor string                `json:"pendingFor,omitempty"` // … and which phone it is for
}

var downloadsMu sync.Mutex

// the audio files a phone can play, and the only names the catalog accepts
var phoneAudio = regexp.MustCompile(`(?i)^\.(mp3|m4a|aac|ogg|oga|opus|flac|wav|webm|mka|aiff|aif|wv|ape|alac|mp4|ts)$`)

func downloadsDir() string { return filepath.Join(dataDir(), "Downloads") }

// readDownloads: the caller holds downloadsMu while it reads and commits a change
func readDownloads() (downloadCatalog, error) {
	catalog := downloadCatalog{Tracks: map[string]savedAudio{}, Lists: map[string]savedList{}}
	data, err := os.ReadFile(filepath.Join(dataDir(), "downloads.json"))
	if errors.Is(err, os.ErrNotExist) {
		return catalog, nil
	}
	if err != nil {
		return catalog, err
	}
	err = json.Unmarshal(data, &catalog)
	if catalog.Tracks == nil {
		catalog.Tracks = map[string]savedAudio{}
	}
	if catalog.Lists == nil {
		catalog.Lists = map[string]savedList{}
	}
	return catalog, err
}

// writeDownloads replaces downloads.json in one step (a temp file renamed over it)
func writeDownloads(catalog downloadCatalog) error {
	data, err := json.Marshal(catalog)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dataDir(), "downloads-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dataDir(), "downloads.json"))
}

func downloadID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// downloadKey: the same song is the same key, whichever playlist it comes from
func downloadKey(track Track) string {
	if track.URL != "" {
		return downloadID(track.URL)
	}
	return downloadID(strings.ToLower(strings.Join(strings.Fields(track.Query+" "+track.Artist+" "+track.Title), " ")))
}

// path: only a plain audio file name inside the Downloads folder counts
func (item savedAudio) path() string {
	if item.Name == "" || filepath.Base(item.Name) != item.Name || !phoneAudio.MatchString(filepath.Ext(item.Name)) {
		return ""
	}
	return filepath.Join(downloadsDir(), item.Name)
}

func (item savedAudio) exists() bool {
	p := item.path()
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && st.Size() == item.Size
}

func downloadName(track Track, key, extension string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`\/:*?"<>|`, r) {
			return ' '
		}
		return r
	}, track.Display())
	runes := []rune(strings.Join(strings.Fields(name), " "))
	name = strings.Trim(string(runes[:min(len(runes), 60)]), " .")
	if name == "" {
		name = "audio"
	}
	return key[:12] + " - " + name + extension
}

// saveDesktopTrack downloads one track unless it is already saved.
// newFile = false: it was there before.
func saveDesktopTrack(track Track) (key string, newFile bool, err error) {
	key = downloadKey(track)
	downloadsMu.Lock()
	catalog, err := readDownloads()
	downloadsMu.Unlock()
	if err != nil {
		return key, false, err
	}
	if catalog.Tracks[key].exists() {
		return key, false, nil
	}
	if isLocal(track) { // a file of the Downloads folder itself (opened from "My downloads")
		path := expandPath(track.URL)
		if filepath.Dir(path) == downloadsDir() {
			for storedKey, item := range catalog.Tracks {
				if item.path() == path && item.exists() {
					return storedKey, false, nil
				}
			}
		}
	}
	dir := downloadsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return key, false, err
	}
	temp, err := os.MkdirTemp(dir, ".audio-")
	if err != nil {
		return key, false, err
	}
	defer os.RemoveAll(temp)
	path, err := retrieveAudio(track, temp)
	if err != nil {
		return key, false, err
	}
	file, err := os.Open(path)
	if err != nil {
		return key, false, err
	}
	digest := sha256.New()
	n, err := io.Copy(digest, file)
	file.Close()
	if err != nil {
		return key, false, err
	}
	if n == 0 {
		return key, false, errors.New("empty audio file")
	}
	item := savedAudio{ID: hex.EncodeToString(digest.Sum(nil)), Name: downloadName(track, key, strings.ToLower(filepath.Ext(path))), Size: n,
		Track: Track{Title: track.Title, Artist: track.Artist, Duration: track.Duration}}
	if err := os.Rename(path, item.path()); err != nil {
		return key, false, err
	}
	downloadsMu.Lock()
	defer downloadsMu.Unlock()
	if catalog, err = readDownloads(); err == nil {
		catalog.Tracks[key] = item
		err = writeDownloads(catalog)
	}
	return key, err == nil, err
}

// retrieveAudio puts the track's audio into temp: a copy of a local file, or yt-dlp
// for YouTube / SoundCloud / a search / a Subsonic stream
func retrieveAudio(track Track, temp string) (string, error) {
	if isLocal(track) {
		if track.isSegment() {
			return "", errors.New(T("dl.noSegment"))
		}
		name := expandPath(track.URL)
		extension := strings.ToLower(filepath.Ext(name))
		if !phoneAudio.MatchString(extension) {
			return "", errors.New(T("dl.badFormat"))
		}
		source, err := os.Open(name)
		if err != nil {
			return "", err
		}
		defer source.Close()
		if info, err := source.Stat(); err != nil || !info.Mode().IsRegular() {
			return "", errors.New(T("dl.badFormat"))
		}
		path := filepath.Join(temp, "audio"+extension)
		target, err := os.Create(path)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(target, source)
		if closeErr := target.Close(); err == nil {
			err = closeErr
		}
		return path, err
	}
	bin := findBin("yt-dlp", "")
	if bin == "" {
		return "", errors.New(T("noYtdlp"))
	}
	target := track.URL
	if track.Source == "sub" {
		target = track.PlayURL()
	}
	if target == "" {
		query := strings.TrimSpace(track.Query)
		if query == "" {
			query = track.Display()
		}
		target = "ytsearch1:" + query
	} else if u, err := url.Parse(target); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New(T("dl.badURL"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--ignore-config", "--no-playlist", "--no-warnings", "--socket-timeout", "12",
		"--retries", "2", "--format", "bestaudio[ext~='^(m4a|webm|mp3|ogg|opus|aac|flac)$']/bestaudio/best",
		"--print", "after_move:filepath", "--output", filepath.Join(temp, "audio.%(ext)s"), "--", target)
	hideWindow(cmd)
	if _, err := cmd.Output(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && len(exit.Stderr) > 0 {
			return "", errors.New(firstLine(string(exit.Stderr)))
		}
		return "", err
	}
	files, err := os.ReadDir(temp)
	if err != nil {
		return "", err
	}
	for _, file := range files {
		if file.Type().IsRegular() && phoneAudio.MatchString(filepath.Ext(file.Name())) {
			return filepath.Join(temp, file.Name()), nil
		}
	}
	return "", errors.New(T("dl.noFile"))
}

// downloadSelection: whole = the selected album / playlist row, or the open list;
// otherwise the selected track, or the one playing
func (m *model) downloadSelection(whole bool) tea.Cmd {
	selection := m.selTrack()
	if whole {
		if selection != nil && (selection.Kind == "album" || selection.Kind == "playlist") {
			row := *selection
			m.downloads.resolving++
			return func() tea.Msg {
				list, err := openList(row)
				if err == nil && list.Origin == "" {
					list.Origin = row.URL
				}
				return downloadPlaylistMsg{list, err}
			}
		}
		if list := m.curList(); list != nil {
			return m.enqueueDownloads(list.Tracks, list)
		}
	} else {
		if selection == nil || selection.Kind != "" {
			selection = m.nowPlaying()
		}
		if selection != nil {
			return m.enqueueDownloads([]Track{*selection}, nil)
		}
	}
	m.setStatus(errMsg(T("dl.select")))
	return nil
}

// savedPlaybackPath: the downloaded file of a track, "" when it is not downloaded (or
// is a file of this computer anyway). Any playlist's copy of the track finds it.
func savedPlaybackPath(track Track) string {
	if isLocal(track) || track.Kind != "" {
		return ""
	}
	downloadsMu.Lock()
	catalog, err := readDownloads()
	downloadsMu.Unlock()
	if err == nil {
		if item := catalog.Tracks[downloadKey(track)]; item.exists() {
			return item.path()
		}
	}
	return ""
}

// showDownloads: "My downloads" — every saved file as a list that plays from disk
func (m *model) showDownloads() {
	downloadsMu.Lock()
	catalog, err := readDownloads()
	downloadsMu.Unlock()
	if err != nil {
		m.setStatus(errMsg(err.Error()))
		return
	}
	list := &Playlist{Name: T("dl.open")}
	seen := make(map[string]bool)
	for _, item := range catalog.Tracks {
		if seen[item.ID] || !item.exists() {
			continue
		}
		seen[item.ID] = true
		track := item.Track
		track.URL, track.Source = item.path(), "local"
		list.Tracks = append(list.Tracks, track)
	}
	if len(list.Tracks) == 0 {
		m.setStatus(errMsg(T("dl.empty")))
		return
	}
	sort.Slice(list.Tracks, func(i, j int) bool {
		a, b := list.Tracks[i], list.Tracks[j]
		if a.Display() == b.Display() {
			return a.URL < b.URL
		}
		return a.Display() < b.Display()
	})
	m.showList(list)
}

// openDownloads opens the Downloads folder in the file manager
func openDownloads() tea.Cmd {
	return func() tea.Msg {
		dir := downloadsDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return statusMsg(errMsg(err.Error()))
		}
		var command *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			command = exec.Command("explorer.exe", dir)
		case "darwin":
			command = exec.Command("open", dir)
		default:
			command = exec.Command("xdg-open", dir)
		}
		if err := command.Start(); err != nil {
			return statusMsg(errMsg(err.Error()))
		}
		go command.Wait()
		return statusMsg(okMsg(dir))
	}
}
