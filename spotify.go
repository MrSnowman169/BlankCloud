package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const spotifyRedirect = "http://127.0.0.1:8898/callback"

var spIDRe = regexp.MustCompile(`(playlist|album)[/:]([A-Za-z0-9]{22})`)

func importSpotify(cfg *Config, link string, status func(string)) (*Playlist, error) {
	liked := strings.EqualFold(link, "liked") || strings.Contains(link, "collection/tracks")
	m := spIDRe.FindStringSubmatch(link)
	if m == nil && !liked {
		return nil, errors.New(T("spNoID"))
	}

	// 1) Official API with user login (works for your own / followed playlists, albums, liked songs)
	var apiErr error
	if cfg.SpotifyClientID != "" {
		tok, err := spotifyToken(cfg, status)
		if err == nil {
			var p *Playlist
			switch {
			case liked:
				p, err = spLiked(tok, status)
			case m[1] == "album":
				p, err = spAlbum(tok, m[2])
			default:
				p, err = spPlaylist(tok, m[2], status)
			}
			if err == nil && len(p.Tracks) > 0 {
				return p, nil
			}
		}
		apiErr = err
	}
	if liked {
		if apiErr == nil {
			apiErr = errors.New(T("spLikedKey"))
		}
		return nil, apiErr
	}
	// 2) Fallback: public embed page, no key required
	status(T("spEmbed"))
	p, err := spEmbed(m[1], m[2])
	if err != nil && apiErr != nil {
		return nil, fmt.Errorf("API: %v; embed: %v", apiErr, err)
	}
	return p, err
}

// ---------- OAuth: Authorization Code + PKCE (no client secret needed) ----------

func spotifyToken(cfg *Config, status func(string)) (string, error) {
	if cfg.SpotifyRefreshToken != "" {
		tok, refresh, err := spTokenReq(url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {cfg.SpotifyRefreshToken}, "client_id": {cfg.SpotifyClientID},
		})
		if err == nil {
			if refresh != "" {
				cfg.SpotifyRefreshToken = refresh
				cfg.Save()
			}
			return tok, nil
		}
		cfg.SpotifyRefreshToken = ""
	}

	verifier := randStr(64)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randStr(16)

	auth := "https://accounts.spotify.com/authorize?" + url.Values{
		"client_id": {cfg.SpotifyClientID}, "response_type": {"code"}, "redirect_uri": {spotifyRedirect},
		"code_challenge_method": {"S256"}, "code_challenge": {challenge}, "state": {state},
		"scope": {"playlist-read-private playlist-read-collaborative user-library-read"},
	}.Encode()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	srv := &http.Server{Addr: "127.0.0.1:8898", Handler: mux}
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state || q.Get("code") == "" {
			fmt.Fprint(w, "BlankCloud: authorization error")
			errCh <- errors.New(Tf("spDenied", q.Get("error")))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<body style="background:#11141c;color:#8fd3ff;font:20px monospace;text-align:center;padding-top:20vh">`+
			html.EscapeString(T("spOK"))+`</body>`)
		codeCh <- q.Get("code")
	})
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()
	defer func() {
		ctx, c := context.WithTimeout(context.Background(), time.Second)
		srv.Shutdown(ctx)
		c()
	}()

	status(T("spBrowser"))
	openBrowser(auth)
	var code string
	select {
	case code = <-codeCh:
	case err := <-errCh:
		return "", err
	case <-time.After(2 * time.Minute):
		return "", errors.New(T("spTimeout"))
	}
	tok, refresh, err := spTokenReq(url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {spotifyRedirect},
		"client_id": {cfg.SpotifyClientID}, "code_verifier": {verifier},
	})
	if err != nil {
		return "", err
	}
	cfg.SpotifyRefreshToken = refresh
	cfg.Save()
	return tok, nil
}

func spTokenReq(v url.Values) (string, string, error) {
	resp, err := httpc.PostForm("https://accounts.spotify.com/api/token", v)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var r struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error_description"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if r.AccessToken == "" {
		return "", "", fmt.Errorf("spotify token: %s", r.Error)
	}
	return r.AccessToken, r.RefreshToken, nil
}

func randStr(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}

func openBrowser(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		c = exec.Command("open", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	c.Start()
}

// ---------- Web API ----------

type spTrackObj struct {
	Name       string `json:"name"`
	DurationMs int    `json:"duration_ms"`
	Type       string `json:"type"`
	Artists    []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Images []struct {
			URL   string `json:"url"`
			Width int    `json:"width"`
		} `json:"images"`
	} `json:"album"`
}

func (s spTrackObj) Track(cover string) Track {
	var as []string
	for _, a := range s.Artists {
		as = append(as, a.Name)
	}
	t := Track{Title: s.Name, Artist: strings.Join(as, ", "), Duration: s.DurationMs / 1000, Source: "sp", Cover: cover}
	if n := len(s.Album.Images); n > 0 {
		t.Cover = s.Album.Images[min(1, n-1)].URL // ~300px
	}
	first := t.Artist
	if len(as) > 0 {
		first = as[0]
	}
	t.Query = first + " - " + s.Name
	return t
}

func spGet(tok, u string, out any) error {
	return getJSON(u, map[string]string{"Authorization": "Bearer " + tok}, out)
}

func spPlaylist(tok, id string, status func(string)) (*Playlist, error) {
	var meta struct {
		Name string `json:"name"`
	}
	if err := spGet(tok, "https://api.spotify.com/v1/playlists/"+id+"?fields=name", &meta); err != nil {
		return nil, err
	}
	p := &Playlist{Name: meta.Name, Origin: "spotify:playlist:" + id}
	// Feb 2026 API renamed /tracks -> /items and "track" -> "item"; we accept both.
	next := "https://api.spotify.com/v1/playlists/" + id + "/items?limit=50"
	for next != "" {
		var r struct {
			Next  string `json:"next"`
			Items []struct {
				Item  *spTrackObj `json:"item"`
				Track *spTrackObj `json:"track"`
			} `json:"items"`
		}
		if err := spGet(tok, next, &r); err != nil {
			if len(p.Tracks) == 0 && strings.Contains(next, "/items") {
				next = strings.Replace(next, "/items", "/tracks", 1) // older API
				continue
			}
			return nil, err
		}
		for _, it := range r.Items {
			t := it.Item
			if t == nil {
				t = it.Track
			}
			if t != nil && t.Name != "" && t.Type != "episode" {
				p.Tracks = append(p.Tracks, t.Track(""))
			}
		}
		status(Tf("spN", len(p.Tracks)))
		next = r.Next
	}
	return p, nil
}

func spAlbum(tok, id string) (*Playlist, error) {
	var a struct {
		Name    string `json:"name"`
		Artists []struct {
			Name string `json:"name"`
		} `json:"artists"`
		Images []struct {
			URL string `json:"url"`
		} `json:"images"`
		Tracks struct {
			Items []spTrackObj `json:"items"`
		} `json:"tracks"`
	}
	if err := spGet(tok, "https://api.spotify.com/v1/albums/"+id, &a); err != nil {
		return nil, err
	}
	cover := ""
	if n := len(a.Images); n > 0 {
		cover = a.Images[min(1, n-1)].URL
	}
	name := a.Name
	if len(a.Artists) > 0 {
		name = a.Artists[0].Name + " — " + a.Name
	}
	p := &Playlist{Name: name, Origin: "spotify:album:" + id}
	for _, t := range a.Tracks.Items {
		p.Tracks = append(p.Tracks, t.Track(cover))
	}
	return p, nil
}

func spLiked(tok string, status func(string)) (*Playlist, error) {
	p := &Playlist{Name: "Spotify ♥ Liked", Origin: "spotify:liked"}
	next := "https://api.spotify.com/v1/me/tracks?limit=50"
	for next != "" {
		var r struct {
			Next  string `json:"next"`
			Items []struct {
				Track spTrackObj `json:"track"`
			} `json:"items"`
		}
		if err := spGet(tok, next, &r); err != nil {
			return nil, err
		}
		for _, it := range r.Items {
			p.Tracks = append(p.Tracks, it.Track.Track(""))
		}
		status(fmt.Sprintf("Spotify liked: %d…", len(p.Tracks)))
		next = r.Next
	}
	return p, nil
}

// ---------- embed fallback (no auth) ----------

var nextDataRe = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__" type="application/json">(.*?)</script>`)

func spEmbed(kind, id string) (*Playlist, error) {
	req, _ := http.NewRequest("GET", "https://open.spotify.com/embed/"+kind+"/"+id, nil)
	req.Header.Set("User-Agent", ua)
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	m := nextDataRe.FindSubmatch(body)
	if m == nil {
		return nil, fmt.Errorf("embed: HTTP %d, данных нет (плейлист приватный?)", resp.StatusCode)
	}
	var d struct {
		Props struct {
			PageProps struct {
				State struct {
					Data struct {
						Entity struct {
							Name     string `json:"name"`
							Title    string `json:"title"`
							Subtitle string `json:"subtitle"`
							CoverArt struct {
								Sources []struct {
									URL   string `json:"url"`
									Width int    `json:"width"`
								} `json:"sources"`
							} `json:"coverArt"`
							VisualIdentity struct {
								Image []struct {
									URL      string `json:"url"`
									MaxWidth int    `json:"maxWidth"`
								} `json:"image"`
							} `json:"visualIdentity"`
							TrackList []struct {
								URI      string `json:"uri"`
								Title    string `json:"title"`
								Subtitle string `json:"subtitle"`
								Duration int    `json:"duration"`
							} `json:"trackList"`
						} `json:"entity"`
					} `json:"data"`
				} `json:"state"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(m[1], &d); err != nil {
		return nil, err
	}
	e := d.Props.PageProps.State.Data.Entity
	cover := ""
	for _, s := range e.CoverArt.Sources {
		cover = s.URL
		if s.Width >= 250 {
			break
		}
	}
	if cover == "" {
		for _, s := range e.VisualIdentity.Image {
			cover = s.URL
			if s.MaxWidth >= 250 {
				break
			}
		}
	}
	name := e.Name
	if name == "" {
		name = e.Title
	}
	p := &Playlist{Name: html.UnescapeString(name), Origin: "spotify:" + kind + ":" + id}
	for _, t := range e.TrackList {
		artist := strings.ReplaceAll(html.UnescapeString(t.Subtitle), " ", " ")
		first := strings.Split(artist, ",")[0]
		p.Tracks = append(p.Tracks, Track{
			Title: html.UnescapeString(t.Title), Artist: artist, Duration: t.Duration / 1000,
			Query: first + " - " + t.Title, Cover: cover, Source: "sp",
			// embed gives no per-track art: remember the id, album art is fetched via oEmbed on play
			SpID: strings.TrimPrefix(t.URI, "spotify:track:"),
		})
	}
	if len(p.Tracks) == 0 {
		return nil, errors.New("embed: треков не найдено")
	}
	return p, nil
}
