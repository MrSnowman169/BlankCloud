package main

import (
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
