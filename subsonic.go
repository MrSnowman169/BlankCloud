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

type subsonicSong struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"`
	CoverArt string `json:"coverArt"`
	IsDir    bool   `json:"isDir"`
	IsVideo  bool   `json:"isVideo"`
}

type subsonicResp struct {
	R struct {
		Status string `json:"status"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Search struct {
			Song []subsonicSong `json:"song"`
		} `json:"searchResult3"`
		Random struct {
			Song []subsonicSong `json:"song"`
		} `json:"randomSongs"`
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
		t := Track{Title: sanitize(s.Title), Artist: sanitize(s.Artist), Duration: s.Duration, URL: subsonicPrefix + s.ID, Source: "sub"}
		if s.CoverArt != "" {
			t.Cover = subsonicPrefix + "cover:" + s.CoverArt
		}
		out = append(out, t)
	}
	return out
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
	r, err := subsonic.call("search3", url.Values{"query": {q}, "songCount": {fmt.Sprint(n)}, "artistCount": {"0"}, "albumCount": {"0"}})
	if err != nil {
		return nil, err
	}
	return subsonicTracks(r.R.Search.Song), nil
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
