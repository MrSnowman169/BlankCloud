package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var httpc = &http.Client{Timeout: 20 * time.Second}

const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

func getJSON(u string, hdr map[string]string, out any) error {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", ua)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ---------------- yt-dlp helpers ----------------

type ytdlpEntry struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Uploader   string  `json:"uploader"`
	Channel    string  `json:"channel"`
	Duration   float64 `json:"duration"`
	URL        string  `json:"url"`
	WebURL     string  `json:"webpage_url"`
	IEKey      string  `json:"ie_key"`
	Thumbnails []struct {
		URL   string `json:"url"`
		Width int    `json:"width"`
	} `json:"thumbnails"`
}

func ytdlp(target string) (string, []ytdlpEntry, error) { return ytdlpLimit(target, 500) }

func ytdlpLimit(target string, limit int) (string, []ytdlpEntry, error) {
	bin := findBin("yt-dlp", "")
	if bin == "" {
		return "", nil, errors.New(T("noYtdlp"))
	}
	// cap huge channels/sets so import stays fast and the library small
	cmd := exec.Command(bin, "--flat-playlist", "-J", "--no-warnings", "--ignore-errors", "--playlist-end", strconv.Itoa(limit), target)
	hideWindow(cmd)
	out, err := cmd.Output()
	out = bytes.TrimPrefix(out, []byte("\xef\xbb\xbf"))
	if len(out) == 0 {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", nil, errors.New(firstLine(string(ee.Stderr)))
		}
		return "", nil, fmt.Errorf("yt-dlp: %v", err)
	}
	var d struct {
		Title   string       `json:"title"`
		Entries []ytdlpEntry `json:"entries"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		return "", nil, err
	}
	return d.Title, d.Entries, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	return s
}

func entryToTrack(e ytdlpEntry, src string) Track {
	t := Track{Title: e.Title, Artist: e.Channel, Duration: int(e.Duration), Source: src}
	if t.Artist == "" {
		t.Artist = e.Uploader
	}
	t.URL = e.URL
	if e.WebURL != "" {
		t.URL = e.WebURL
	}
	if src == "yt" && e.ID != "" {
		t.URL = "https://www.youtube.com/watch?v=" + e.ID
		t.Cover = ytThumb(e.ID)
	}
	if src == "sc" {
		for _, th := range e.Thumbnails {
			if strings.Contains(th.URL, "t300x300") || strings.Contains(th.URL, "t500x500") {
				t.Cover = th.URL
				break
			}
		}
		if t.Cover == "" && len(e.Thumbnails) > 0 {
			t.Cover = e.Thumbnails[len(e.Thumbnails)-1].URL
		}
	}
	if src == "sc" {
		if t.Artist == "" { // flat set/user entries have no uploader: take it from the URL
			if u, err := url.Parse(t.URL); err == nil {
				if p := strings.Split(strings.Trim(u.Path, "/"), "/"); len(p) > 1 {
					t.Artist = p[0]
				}
			}
		}
		t.Title = strings.TrimSpace(junkRe.ReplaceAllString(t.Title, ""))
		return t
	}
	t.Title, t.Artist = cleanTitle(t.Title, t.Artist)
	return t
}

func ytThumb(id string) string { return "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg" }

var junkRe = regexp.MustCompile(`(?i)\s*[\(\[](official|lyric|audio|video|music video|hd|4k|visualizer|официальн|премьера|клип|аудио|lyrics|текст)[^\)\]]*[\)\]]`)

// "Artist - Song (Official Video)" + channel "ArtistVEVO" -> ("Song", "Artist")
func cleanTitle(title, artist string) (string, string) {
	title = strings.TrimSpace(junkRe.ReplaceAllString(title, ""))
	artist = strings.TrimSuffix(strings.TrimSuffix(artist, " - Topic"), "VEVO")
	for _, sep := range []string{" - ", " — ", " – "} {
		if i := strings.Index(title, sep); i > 0 {
			return strings.TrimSpace(title[i+len(sep):]), strings.TrimSpace(title[:i])
		}
	}
	return title, strings.TrimSpace(artist)
}

// oembedCover finds the real artwork for tracks imported without it:
// Spotify (embed imports) and SoundCloud (set entries). No API key needed.
func oembedCover(t Track) string {
	var u string
	switch {
	case t.SpID != "":
		u = "https://open.spotify.com/oembed?url=" + url.QueryEscape("spotify:track:"+t.SpID)
	case t.Source == "sc" && t.URL != "":
		u = "https://soundcloud.com/oembed?format=json&url=" + url.QueryEscape(t.URL)
	default:
		return ""
	}
	var r struct {
		Thumb string `json:"thumbnail_url"`
	}
	if getJSON(u, nil, &r) != nil {
		return ""
	}
	return strings.Replace(r.Thumb, "t500x500", "t300x300", 1)
}

// resolveStream asks yt-dlp for the direct audio stream URL (used to prefetch the next track).
func resolveStream(t Track) (string, error) {
	if isLocal(t) || t.Source == "sub" { // nothing for yt-dlp to resolve
		return t.PlayURL(), nil
	}
	bin := findBin("yt-dlp", "")
	if bin == "" {
		return "", errors.New("no yt-dlp")
	}
	target := t.URL
	if target == "" {
		target = strings.TrimPrefix(t.PlayURL(), "ytdl://")
	}
	cmd := exec.Command(bin, "-f", "bestaudio/best", "-g", "--no-warnings", "--no-playlist", target)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	u := firstLine(string(bytes.TrimPrefix(out, []byte("\xef\xbb\xbf"))))
	if !strings.HasPrefix(u, "http") {
		return "", errors.New("bad url")
	}
	return u, nil
}

// ---------------- search ----------------

func SearchYouTube(cfg *Config, q string, n int) ([]Track, error) {
	if cfg.YouTubeAPIKey != "" && n <= 50 {
		var r struct {
			Items []struct {
				ID      struct{ VideoID string } `json:"id"`
				Snippet struct {
					Title        string `json:"title"`
					ChannelTitle string `json:"channelTitle"`
				} `json:"snippet"`
			} `json:"items"`
		}
		u := "https://www.googleapis.com/youtube/v3/search?part=snippet&type=video&maxResults=" + strconv.Itoa(min(n, 50)) + "&q=" +
			url.QueryEscape(q) + "&key=" + url.QueryEscape(cfg.YouTubeAPIKey)
		if err := getJSON(u, nil, &r); err == nil {
			var out []Track
			for _, it := range r.Items {
				t := Track{Source: "yt", URL: "https://www.youtube.com/watch?v=" + it.ID.VideoID, Cover: ytThumb(it.ID.VideoID)}
				t.Title, t.Artist = cleanTitle(htmlUnescape(it.Snippet.Title), it.Snippet.ChannelTitle)
				out = append(out, t)
			}
			return out, nil
		}
		// quota exceeded etc. -> fall back to yt-dlp
	}
	_, es, err := ytdlpLimit("ytsearch"+strconv.Itoa(n)+":"+q, n)
	if err != nil {
		return nil, err
	}
	var out []Track
	for _, e := range es {
		out = append(out, entryToTrack(e, "yt"))
	}
	return out, nil
}

func SearchSoundCloud(cfg *Config, q string, n int) ([]Track, error) {
	if cfg.SoundCloudClientID != "" {
		var r struct {
			Collection []scTrack `json:"collection"`
		}
		u := "https://api-v2.soundcloud.com/search/tracks?limit=" + strconv.Itoa(min(n, 200)) + "&q=" + url.QueryEscape(q) + "&client_id=" + url.QueryEscape(cfg.SoundCloudClientID)
		if err := getJSON(u, nil, &r); err == nil {
			var out []Track
			for _, s := range r.Collection {
				out = append(out, s.Track())
			}
			return out, nil
		}
	}
	_, es, err := ytdlpLimit("scsearch"+strconv.Itoa(n)+":"+q, n)
	if err != nil {
		return nil, err
	}
	var out []Track
	for _, e := range es {
		out = append(out, entryToTrack(e, "sc"))
	}
	return out, nil
}

type scTrack struct {
	Title     string `json:"title"`
	Duration  int    `json:"duration"`
	Permalink string `json:"permalink_url"`
	Artwork   string `json:"artwork_url"`
	User      struct {
		Username string `json:"username"`
	} `json:"user"`
}

func (s scTrack) Track() Track {
	return Track{Title: s.Title, Artist: s.User.Username, Duration: s.Duration / 1000,
		URL: s.Permalink, Cover: strings.Replace(s.Artwork, "-large", "-t300x300", 1), Source: "sc"}
}

var htmlRepl = strings.NewReplacer("&amp;", "&", "&#39;", "'", "&quot;", `"`, "&lt;", "<", "&gt;", ">")

func htmlUnescape(s string) string { return htmlRepl.Replace(s) }

// ---------------- import ----------------

// Import detects the service by URL and returns a ready playlist.
func Import(cfg *Config, link string, status func(string)) (*Playlist, error) {
	link = strings.TrimSpace(link)
	low := strings.ToLower(link)
	switch {
	case strings.Contains(low, "spotify"):
		return importSpotify(link, status)
	case strings.Contains(low, "youtube.com") || strings.Contains(low, "youtu.be"):
		return importYouTube(cfg, link, status)
	case strings.Contains(low, "soundcloud.com"):
		return importYtdlp(link, "sc", status)
	}
	return nil, errors.New(T("badLink"))
}

var listRe = regexp.MustCompile(`[?&]list=([A-Za-z0-9_-]+)`)

var (
	chanRe = regexp.MustCompile(`youtube\.com/(@[^/?]+|channel/[^/?]+|c/[^/?]+|user/[^/?]+)`)
	tabRe  = regexp.MustCompile(`/(videos|releases|playlists|streams)$`)
)

func importYouTube(cfg *Config, link string, status func(string)) (*Playlist, error) {
	m := listRe.FindStringSubmatch(link)
	if m == nil {
		// artist / channel page: import its uploads
		if chanRe.MatchString(link) {
			u := strings.Replace(link, "music.youtube.com", "www.youtube.com", 1)
			u = strings.TrimRight(strings.SplitN(u, "?", 2)[0], "/")
			if !tabRe.MatchString(u) {
				u += "/videos"
			}
			p, err := importYtdlp(u, "yt", status)
			if p != nil {
				p.Name = strings.TrimSuffix(p.Name, " - Videos")
			}
			return p, err
		}
		return nil, errors.New(T("notPlaylist"))
	}
	id := m[1]
	if cfg.YouTubeAPIKey != "" && !strings.HasPrefix(id, "RD") {
		if p, err := ytAPIPlaylist(cfg, id, status); err == nil {
			return p, nil
		}
	}
	return importYtdlp("https://www.youtube.com/playlist?list="+id, "yt", status)
}

func ytAPIPlaylist(cfg *Config, id string, status func(string)) (*Playlist, error) {
	key := url.QueryEscape(cfg.YouTubeAPIKey)
	var meta struct {
		Items []struct {
			Snippet struct{ Title string } `json:"snippet"`
		} `json:"items"`
	}
	if err := getJSON("https://www.googleapis.com/youtube/v3/playlists?part=snippet&id="+id+"&key="+key, nil, &meta); err != nil {
		return nil, err
	}
	p := &Playlist{Name: "YouTube playlist", Origin: "yt:" + id}
	if len(meta.Items) > 0 {
		p.Name = meta.Items[0].Snippet.Title
	}
	tok := ""
	for {
		var r struct {
			NextPageToken string `json:"nextPageToken"`
			Items         []struct {
				Snippet struct {
					Title                  string                   `json:"title"`
					VideoOwnerChannelTitle string                   `json:"videoOwnerChannelTitle"`
					ResourceID             struct{ VideoID string } `json:"resourceId"`
				} `json:"snippet"`
			} `json:"items"`
		}
		u := "https://www.googleapis.com/youtube/v3/playlistItems?part=snippet&maxResults=50&playlistId=" + id + "&key=" + key + "&pageToken=" + tok
		if err := getJSON(u, nil, &r); err != nil {
			return nil, err
		}
		for _, it := range r.Items {
			s := it.Snippet
			if s.Title == "Deleted video" || s.Title == "Private video" {
				continue
			}
			t := Track{Source: "yt", URL: "https://www.youtube.com/watch?v=" + s.ResourceID.VideoID, Cover: ytThumb(s.ResourceID.VideoID)}
			t.Title, t.Artist = cleanTitle(s.Title, s.VideoOwnerChannelTitle)
			p.Tracks = append(p.Tracks, t)
		}
		status(Tf("loadedN", len(p.Tracks)))
		if r.NextPageToken == "" {
			break
		}
		tok = r.NextPageToken
	}
	return p, nil
}

func importYtdlp(link, src string, status func(string)) (*Playlist, error) {
	status(T("ytdlpReads"))
	title, es, err := ytdlp(link)
	if err != nil {
		return nil, err
	}
	if title == "" {
		title = "Imported"
	}
	p := &Playlist{Name: title, Origin: link}
	for _, e := range es {
		if e.Title == "" && e.URL == "" {
			continue
		}
		p.Tracks = append(p.Tracks, entryToTrack(e, src))
	}
	if len(p.Tracks) == 0 {
		return nil, errors.New(T("emptyPl"))
	}
	return p, nil
}
