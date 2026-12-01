package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// Spotify: import of public playlists and albums by link, through Spotify's
// public embed page — no account, no Client ID. (Spotify doesn't let third-party
// apps stream audio, so the tracks play from YouTube.)

var spIDRe = regexp.MustCompile(`(playlist|album)[/:]([A-Za-z0-9]{22})`)

func importSpotify(link string, status func(string)) (*Playlist, error) {
	m := spIDRe.FindStringSubmatch(link)
	if m == nil {
		return nil, errors.New(T("spNoID"))
	}
	status(T("spEmbed"))
	return spEmbed(m[1], m[2])
}

// ---------- public embed page ----------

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
