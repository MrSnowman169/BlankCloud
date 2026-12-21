package main

import (
	"bufio"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"
)

// Subsonic: your own music server (Navidrome, Airsonic, Gonic, Nextcloud Music, the original
// Subsonic…) as the SUB search source. Set it up with `blankcloud --subsonic`. The password is
// not kept: only the salted token the Subsonic API signs requests with.

type SubsonicConf struct {
	URL   string `json:"url,omitempty"`
	User  string `json:"user,omitempty"`
	Salt  string `json:"salt,omitempty"`
	Token string `json:"token,omitempty"` // md5(password + salt)
}

func (s SubsonicConf) ok() bool { return s.URL != "" && s.User != "" && s.Token != "" }

// subsonic: the server of this config, kept here because a Track's PlayURL has no config at hand
var subsonic SubsonicConf

const subsonicPrefix = "subsonic:" // Track.URL of a server song: "subsonic:<id>" (no secret in library.json)

func subsonicToken(password string) (salt, token string) {
	b := make([]byte, 8)
	rand.Read(b)
	salt = hex.EncodeToString(b)
	sum := md5.Sum([]byte(password + salt))
	return salt, hex.EncodeToString(sum[:])
}

// subsonicURL: an API address with the auth parameters
func (s SubsonicConf) apiURL(method string, q url.Values) string {
	if q == nil {
		q = url.Values{}
	}
	q.Set("u", s.User)
	q.Set("t", s.Token)
	q.Set("s", s.Salt)
	q.Set("v", "1.13.0")
	q.Set("c", AppName)
	q.Set("f", "json")
	return strings.TrimRight(s.URL, "/") + "/rest/" + method + "?" + q.Encode()
}

// subID: an id of the Subsonic API. Most servers send strings, the original Subsonic
// sends some ids as numbers: both are read.
type subID string

func (s *subID) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*s = ""
		return nil
	}
	*s = subID(strings.Trim(string(b), `"`))
	return nil
}

type subsonicSong struct {
	ID       subID  `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"`
	CoverArt subID  `json:"coverArt"`
	IsDir    bool   `json:"isDir"`
	IsVideo  bool   `json:"isVideo"`
}

type subsonicArtist struct {
	ID         subID           `json:"id"`
	Name       string          `json:"name"`
	CoverArt   subID           `json:"coverArt"`
	AlbumCount int             `json:"albumCount"`
	Album      []subsonicAlbum `json:"album"` // getArtist only
}

type subsonicAlbum struct {
	ID        subID          `json:"id"`
	Name      string         `json:"name"`
	Artist    string         `json:"artist"`
	Year      int            `json:"year"`
	SongCount int            `json:"songCount"`
	CoverArt  subID          `json:"coverArt"`
	Song      []subsonicSong `json:"song"` // getAlbum only
}

type subsonicPlaylist struct {
	ID        subID          `json:"id"`
	Name      string         `json:"name"`
	Owner     string         `json:"owner"`
	SongCount int            `json:"songCount"`
	CoverArt  subID          `json:"coverArt"`
	Entry     []subsonicSong `json:"entry"` // getPlaylist only
}

type subsonicResp struct {
	R struct {
		Status string `json:"status"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Search struct {
			Artist []subsonicArtist `json:"artist"`
			Album  []subsonicAlbum  `json:"album"`
			Song   []subsonicSong   `json:"song"`
		} `json:"searchResult3"`
		Random struct {
			Song []subsonicSong `json:"song"`
		} `json:"randomSongs"`
		Artists struct {
			Index []struct {
				Artist []subsonicArtist `json:"artist"`
			} `json:"index"`
		} `json:"artists"`
		Artist     subsonicArtist `json:"artist"`
		Album      subsonicAlbum  `json:"album"`
		AlbumList2 struct {
			Album []subsonicAlbum `json:"album"`
		} `json:"albumList2"`
		Playlists struct {
			Playlist []subsonicPlaylist `json:"playlist"`
		} `json:"playlists"`
		Playlist subsonicPlaylist `json:"playlist"`
	} `json:"subsonic-response"`
}

func (s SubsonicConf) call(method string, q url.Values) (*subsonicResp, error) {
	var r subsonicResp
	if err := getJSON(s.apiURL(method, q), nil, &r); err != nil {
		return nil, err
	}
	if r.R.Status != "ok" {
		if r.R.Error != nil {
			return nil, fmt.Errorf("Subsonic %d: %s", r.R.Error.Code, r.R.Error.Message)
		}
		return nil, errors.New("Subsonic: " + T("subBadAnswer"))
	}
	return &r, nil
}

func subsonicTracks(songs []subsonicSong) []Track {
	var out []Track
	for _, s := range songs {
		if s.IsDir || s.IsVideo || s.ID == "" {
			continue
		}
		t := Track{Title: sanitize(s.Title), Artist: sanitize(s.Artist), Duration: s.Duration, URL: subsonicPrefix + string(s.ID), Source: "sub"}
		t.Cover = subCover(s.CoverArt)
		out = append(out, t)
	}
	return out
}

func subCover(id subID) string {
	if id == "" {
		return ""
	}
	return subsonicPrefix + "cover:" + string(id)
}

// ---------- browsing the server's library: artists, albums, playlists ----------
//
// Rows that open a list carry "subsonic:<what>:<id>" in Track.URL (Source "sub"):
// artist:<id> · album:<id> · playlist:<id> · albums (all, by name) · newest · random.

func isSubRow(t Track) bool {
	return t.Source == "sub" && t.Kind != "" && t.Kind != "head" && strings.HasPrefix(t.URL, subsonicPrefix)
}

func subArtistRow(a subsonicArtist) Track {
	return Track{Kind: "artist", Title: sanitize(a.Name), URL: subsonicPrefix + "artist:" + string(a.ID), Source: "sub", Cover: subCover(a.CoverArt)}
}

func subAlbumRow(a subsonicAlbum) Track {
	t := Track{Kind: "album", Title: sanitize(a.Name), Artist: sanitize(a.Artist), URL: subsonicPrefix + "album:" + string(a.ID), Source: "sub", Cover: subCover(a.CoverArt)}
	if a.Year > 0 {
		t.Info = fmt.Sprint(a.Year)
	}
	return t
}

func subPlaylistRow(p subsonicPlaylist) Track {
	return Track{Kind: "playlist", Title: sanitize(p.Name), Artist: sanitize(p.Owner), URL: subsonicPrefix + "playlist:" + string(p.ID), Source: "sub", Cover: subCover(p.CoverArt)}
}

// subListRow: a row that opens a list of the server without playing it (all albums, newest);
// Kind "list" is drawn as a plain row
func subListRow(title, what string) Track {
	return Track{Kind: "list", Title: title, URL: subsonicPrefix + what, Source: "sub"}
}

// subsonicHome: the start page of the server — its playlists, ways into the albums and
// every artist. Opened by an empty search with the SUB source.
func subsonicHome() (*Playlist, error) {
	if !subsonic.ok() {
		return nil, errors.New(T("subNotSet"))
	}
	pls, err := subsonic.call("getPlaylists", nil)
	if err != nil {
		return nil, err
	}
	ars, err := subsonic.call("getArtists", nil)
	if err != nil {
		return nil, err
	}
	p := &Playlist{Name: T("subHome") + " [SUB]"}
	if l := pls.R.Playlists.Playlist; len(l) > 0 {
		p.Tracks = append(p.Tracks, headRow(T("subPlaylists")))
		for _, x := range l {
			p.Tracks = append(p.Tracks, subPlaylistRow(x))
		}
	}
	random := Track{Kind: "playlist", Title: T("subRandom"), URL: subsonicPrefix + "random", Source: "sub"}
	p.Tracks = append(p.Tracks, headRow(T("subAlbums")), subListRow(T("subNewest"), "newest"), subListRow(T("subAllAlbums"), "albums"), random)
	var artists []Track
	for _, ix := range ars.R.Artists.Index {
		for _, a := range ix.Artist {
			artists = append(artists, subArtistRow(a))
		}
	}
	if len(artists) > 0 {
		p.Tracks = append(p.Tracks, headRow(Tf("subArtists", len(artists))))
		p.Tracks = append(p.Tracks, artists...)
	}
	return p, nil
}

// subsonicAlbums: getAlbumList2 page by page (a server answers 500 at most)
func subsonicAlbums(kind string, max int) ([]Track, error) {
	var out []Track
	for off := 0; off < max; off += 500 {
		r, err := subsonic.call("getAlbumList2", url.Values{"type": {kind}, "size": {"500"}, "offset": {fmt.Sprint(off)}})
		if err != nil {
			return out, err
		}
		for _, a := range r.R.AlbumList2.Album {
			out = append(out, subAlbumRow(a))
		}
		if len(r.R.AlbumList2.Album) < 500 {
			break
		}
	}
	return out, nil
}

// openSubsonic opens a row of the server as a list; play: an album, a playlist or the
// random songs start playing at once (like the albums of YouTube Music)
func openSubsonic(t Track) (p *Playlist, play bool, err error) {
	if !subsonic.ok() {
		return nil, false, errors.New(T("subNotSet"))
	}
	what, id, _ := strings.Cut(strings.TrimPrefix(t.URL, subsonicPrefix), ":")
	switch what {
	case "artist":
		r, err := subsonic.call("getArtist", url.Values{"id": {id}})
		if err != nil {
			return nil, false, err
		}
		a := r.R.Artist
		p = &Playlist{Name: sanitize(a.Name) + " · " + T("kindArtist"), Kind: "artist", Cover: subCover(a.CoverArt)}
		if p.Cover == "" && len(a.Album) > 0 {
			p.Cover = subCover(a.Album[0].CoverArt)
		}
		if len(a.Album) > 0 {
			p.Tracks = append(p.Tracks, headRow(T("secAlbums")))
		}
		for _, al := range a.Album {
			p.Tracks = append(p.Tracks, subAlbumRow(al))
		}
		return p, false, nil
	case "album":
		r, err := subsonic.call("getAlbum", url.Values{"id": {id}})
		if err != nil {
			return nil, false, err
		}
		a := r.R.Album
		p = &Playlist{Name: sanitize(a.Artist) + " — " + sanitize(a.Name), Kind: "album", Cover: subCover(a.CoverArt), Tracks: subsonicTracks(a.Song)}
		if a.Artist == "" {
			p.Name = sanitize(a.Name)
		}
		if a.Year > 0 {
			p.Info = fmt.Sprint(a.Year)
		}
		return p, true, nil
	case "playlist":
		r, err := subsonic.call("getPlaylist", url.Values{"id": {id}})
		if err != nil {
			return nil, false, err
		}
		x := r.R.Playlist
		p = &Playlist{Name: sanitize(x.Name), Kind: "playlist", Cover: subCover(x.CoverArt), Info: sanitize(x.Owner), Tracks: subsonicTracks(x.Entry)}
		return p, true, nil
	case "albums", "newest":
		kind, max := "alphabeticalByName", 5000
		if what == "newest" {
			kind, max = "newest", 100
		}
		ts, err := subsonicAlbums(kind, max)
		if err != nil && len(ts) == 0 {
			return nil, false, err
		}
		return &Playlist{Name: t.Title + " [SUB]", Tracks: ts}, false, nil
	case "random":
		ts, err := SearchSubsonic("*", 100)
		if err != nil {
			return nil, false, err
		}
		return &Playlist{Name: t.Title + " [SUB]", Tracks: ts}, true, nil
	}
	return nil, false, errors.New(T("subBadAnswer"))
}

// SearchSubsonic: songs of the server; "*" (or "random") brings random songs
func SearchSubsonic(q string, n int) ([]Track, error) {
	if !subsonic.ok() {
		return nil, errors.New(T("subNotSet"))
	}
	if n <= 0 || n > 500 {
		n = 500
	}
	q = strings.TrimSpace(q)
	if q == "*" || strings.EqualFold(q, "random") {
		r, err := subsonic.call("getRandomSongs", url.Values{"size": {fmt.Sprint(n)}})
		if err != nil {
			return nil, err
		}
		return subsonicTracks(r.R.Random.Song), nil
	}
	r, err := subsonic.call("search3", url.Values{"query": {q}, "songCount": {fmt.Sprint(n)}, "artistCount": {"5"}, "albumCount": {"10"}})
	if err != nil {
		return nil, err
	}
	// the artists and albums that match come first: Enter opens them
	var out []Track
	for _, a := range r.R.Search.Artist {
		if a.ID != "" {
			out = append(out, subArtistRow(a))
		}
	}
	for _, a := range r.R.Search.Album {
		if a.ID != "" {
			out = append(out, subAlbumRow(a))
		}
	}
	return append(out, subsonicTracks(r.R.Search.Song)...), nil
}

// subsonicResolve: "subsonic:<id>" → the stream address, "subsonic:cover:<id>" → the picture
// (other text comes back as it is). The original file is streamed: no transcoding asked for.
func subsonicResolve(u string) string {
	rest, ok := strings.CutPrefix(u, subsonicPrefix)
	if !ok || !subsonic.ok() {
		return u
	}
	if id, ok := strings.CutPrefix(rest, "cover:"); ok {
		return subsonic.apiURL("getCoverArt", url.Values{"id": {id}, "size": {"300"}})
	}
	return subsonic.apiURL("stream", url.Values{"id": {rest}})
}

// setupSubsonic: `blankcloud --subsonic` asks for the server, the user and the password,
// checks them with a ping and saves the token. An empty address switches the source off.
func setupSubsonic(cfg *Config) {
	enableVT()
	r := bufio.NewReader(os.Stdin)
	fmt.Println(cBold + "Subsonic / Navidrome" + cRst)
	fmt.Println(cGray() + T("subHelp") + cRst)
	addr := ask(r, T("subAddr"))
	if addr == "" {
		cfg.Subsonic = SubsonicConf{}
		cfg.Save()
		fmt.Println(T("subOff"))
		return
	}
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	if u, err := url.Parse(addr); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		fmt.Println(errMsg(T("subBadAddr")))
		return
	}
	user := ask(r, T("subUser"))
	fmt.Print(cA() + " > " + cRst + T("subPass") + ": ")
	var pass string
	if b, err := term.ReadPassword(os.Stdin.Fd()); err == nil {
		pass = string(b)
		fmt.Println()
	} else { // not a terminal (a pipe): read the line as it is
		pass, _ = r.ReadString('\n')
	}
	pass = strings.TrimRight(pass, "\r\n")
	s := SubsonicConf{URL: strings.TrimRight(addr, "/"), User: user}
	s.Salt, s.Token = subsonicToken(pass)
	if _, err := s.call("ping", nil); err != nil {
		fmt.Println(errMsg(err.Error()))
		return
	}
	cfg.Subsonic = s
	cfg.Save()
	fmt.Println(okMsg(T("subSaved")))
}
