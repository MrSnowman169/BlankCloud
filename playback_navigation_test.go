package main

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// nowPlayingModel: "Fixture Song" plays (paused) from the second playlist; the first is open
func nowPlayingModel(t *testing.T, style string) (*model, *Playlist, *Playlist) {
	t.Helper()
	t.Setenv("BLANKCLOUD_HOME", t.TempDir())
	setLang("ru")
	initGlyphs()
	applyTheme("")
	loadKeys(nil)
	song := Track{Title: "Fixture Song", Artist: "Fixture Artist", URL: "https://example.invalid/song", Source: "yt", AID: "UCFIXTURE"}
	other := Track{Title: "Other Song", Artist: "Fixture Artist", URL: "https://example.invalid/other", Source: "yt"}
	first := &Playlist{Name: "Liked", Tracks: []Track{other}}
	album := &Playlist{Name: "Playing Album", Tracks: []Track{other, song}}
	m := newModel(&Config{Style: style, Lang: "ru", NoIntro: true}, &Library{Playlists: []*Playlist{first, album}})
	m.w, m.h, m.playing, m.paused = 151, 42, true, true
	m.queue, m.qIdx, m.qName = []Track{other, song}, 1, album.Name
	return m, first, album
}

// clickZone draws the screen and clicks the first zone with that id
func clickZone(t *testing.T, m *model, id string) tea.Cmd {
	t.Helper()
	m.View()
	for _, z := range m.zones {
		if z.id == id && z.x1 > z.x0 && z.y0 < m.h-1 {
			_, cmd := m.mouse(tea.MouseMsg{X: z.x0, Y: z.y0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
			return cmd
		}
	}
	t.Fatalf("nothing clickable: %s", id)
	return nil
}

// Now Playing in every style, and the karaoke: the title shows the track in its playlist,
// the playlist line opens the queue, the artist opens the artist; Esc comes back
// (2.20, after the pristenskiiMichail fork)
func TestNowPlayingNavigation(t *testing.T) {
	for _, style := range uiStyles {
		for _, karaoke := range []bool{false, true} {
			name := style.id
			if karaoke {
				name += "/karaoke"
			}
			t.Run(name, func(t *testing.T) {
				m, first, album := nowPlayingModel(t, style.id)
				m.karaoke = karaoke
				clickZone(t, m, "song")
				if m.curList() != album || m.trCur != 1 || m.focus != 1 || m.karaoke {
					t.Fatalf("the track is not shown: list %q row %d focus %d karaoke %v", m.curList().Name, m.trCur, m.focus, m.karaoke)
				}
				m.key(keyFor("esc"))
				if m.curList() != first {
					t.Fatal("Esc did not come back to the playlist")
				}
				if karaoke { // the karaoke shows the title and the artist; the queue line is the main view's
					m.karaoke = true
					if cmd := clickZone(t, m, "artist"); cmd == nil || m.karaoke {
						t.Fatal("the artist does not open from the karaoke")
					}
					return
				}
				m.status = "" // Zen shows the queue line where a fresh status would be
				clickZone(t, m, "playingQueue")
				if m.search == nil || m.search.Name != album.Name || m.trCur != 1 || m.qIdx != 1 || !m.paused {
					t.Fatal("the queue did not open on the track, or the playback changed")
				}
				m.key(keyFor("esc"))
				if m.search != nil || m.curList() != first {
					t.Fatal("Esc did not close the queue")
				}
				if cmd := clickZone(t, m, "artist"); cmd == nil {
					t.Fatal("the artist does not open")
				}
			})
		}
	}
}

type artistFixtureHTTP struct{ offline bool }

func (s artistFixtureHTTP) RoundTrip(req *http.Request) (*http.Response, error) {
	code, response := 200, "{}"
	if s.offline {
		code = 503
	} else if strings.HasSuffix(req.URL.Path, "/browse") {
		response = `{"header":{"musicVisualHeaderRenderer":{"title":{"runs":[{"text":"Fixture Artist"}]}}},"sections":[{"musicCarouselShelfRenderer":{"header":{"musicCarouselShelfBasicHeaderRenderer":{"title":{"runs":[{"text":"Albums"}]}}},"contents":[{"musicTwoRowItemRenderer":{"title":{"runs":[{"text":"Fixture Album"}]},"navigationEndpoint":{"browseEndpoint":{"browseId":"MPRE_FIXTURE"}}}}]}}]}`
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(response)), Header: make(http.Header)}, nil
}

// the artist page opens at once with the known tracks; the discography replaces them;
// offline they stay (the fork's test)
func TestArtistPagePreview(t *testing.T) {
	previous := httpc
	defer func() { httpc = previous }()
	for _, style := range uiStyles {
		t.Run(style.id, func(t *testing.T) {
			httpc = &http.Client{Transport: artistFixtureHTTP{}}
			m, _, _ := nowPlayingModel(t, style.id)
			cmd := clickZone(t, m, "artist")
			if cmd == nil || m.search == nil || m.search.Kind != "artist" || len(m.search.Tracks) != 2 || m.search.Info == "" {
				t.Fatalf("the known tracks are not shown at once: %+v", m.search)
			}
			if plain := strings.ToLower(regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(m.View(), "")); !strings.Contains(plain, "other song") {
				t.Log(plain)
				t.Fatal("the preview is not drawn")
			}
			m.Update(cmd())
			if m.search.Kind != "artist" || len(m.search.Tracks) < 2 || m.search.Tracks[len(m.search.Tracks)-1].Title != "Fixture Album" || m.search.Info != "" {
				t.Fatalf("the discography did not replace the preview: %+v", m.search.Tracks)
			}
			m.key(keyFor("esc"))
			httpc = &http.Client{Transport: artistFixtureHTTP{offline: true}}
			m.Update(clickZone(t, m, "artist")())
			if m.search == nil || len(m.search.Tracks) != 2 || m.search.Info != "" {
				t.Fatal("offline, the known tracks are gone")
			}
		})
	}
}

// the track is not in the open list nor in the playlist named like the queue: the queue
// opens with it chosen
func TestRevealFallsBackToQueue(t *testing.T) {
	m, _, album := nowPlayingModel(t, "legacy")
	album.Name = "Renamed"
	m.revealPlayback(false)
	if m.search == nil || m.search.Name != "Playing Album" || m.trCur != 1 {
		t.Fatalf("got %+v row %d", m.search, m.trCur)
	}
}
