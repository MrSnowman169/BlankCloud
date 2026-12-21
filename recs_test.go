package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func hist(ts ...Track) []playEntry {
	var h []playEntry
	for i, t := range ts {
		h = append(h, playEntry{t, int64(i)})
	}
	return h
}

func rt(artist, title string) Track {
	return Track{Title: title, Artist: artist, URL: "https://www.youtube.com/watch?v=" + strings.ReplaceAll(artist+title, " ", "")}
}

// the engine: what comes up in the radio of several seeds ranks first; heard and kept
// tracks are left out; "you may like" has only artists new to you; two per artist
func TestRecommend(t *testing.T) {
	seedA, seedB := rt("Known", "Seed A"), rt("Known", "Seed B")
	radio := map[string][]Track{
		"Seed A": {seedA, rt("Known", "Heard"), rt("Both", "Twice"), rt("Solo", "Once A"), rt("Kept", "Mine"), rt("Many", "M1"), rt("Many", "M2"), rt("Many", "M3")},
		"Seed B": {rt("Both", "Twice"), rt("Other", "Once B"), rt("Known", "Similar by a known artist")},
	}
	fetch := func(s Track) ([]Track, error) { return radio[s.Title], nil }
	similar, fresh, err := recommend(hist(rt("Known", "Heard"), seedA, seedB), []Track{rt("Kept", "Mine")}, fetch)
	if err != nil {
		t.Fatal(err)
	}
	titles := func(ts []Track) string {
		var s []string
		for _, x := range ts {
			s = append(s, x.Title)
		}
		return strings.Join(s, ",")
	}
	if len(fresh) == 0 || fresh[0].Title != "Twice" {
		t.Fatalf("in both radios = first: %s", titles(fresh))
	}
	for _, x := range append(similar, fresh...) {
		switch x.Title {
		case "Heard", "Seed A", "Seed B", "Mine":
			t.Fatalf("%q was heard or is yours", x.Title)
		}
	}
	for _, list := range [][]Track{similar, fresh} { // two of one artist per list at most
		per := map[string]int{}
		for _, x := range list {
			if per[x.Artist]++; per[x.Artist] > recPerArt {
				t.Fatalf("three of %s in one list", x.Artist)
			}
		}
	}
	for _, x := range fresh {
		if x.Artist == "Known" || x.Artist == "Kept" {
			t.Fatalf("%q is not new to you", x.Title)
		}
	}
	if !strings.Contains(titles(similar), "Similar by a known artist") {
		t.Fatalf("similar misses the known artist: %s", titles(similar))
	}
	seen := map[string]bool{}
	for _, x := range append(similar, fresh...) {
		if seen[waveKey(x)] {
			t.Fatalf("%q in both lists", x.Title)
		}
		seen[waveKey(x)] = true
	}
	// no history: nothing, no error; every radio failing: the error
	if s, f, err := recommend(nil, nil, fetch); s != nil || f != nil || err != nil {
		t.Fatal("no history should give nothing")
	}
	if _, _, err := recommend(hist(seedA), nil, func(Track) ([]Track, error) { return nil, errors.New("offline") }); err == nil {
		t.Fatal("the error is lost")
	}
}

// 20 seeds → 8 radios spread over them, 20 tracks in each list at most
func TestRecommendLimits(t *testing.T) {
	var h []Track
	for i := 0; i < 30; i++ {
		h = append(h, rt(fmt.Sprintf("Seed%d", i), "s"))
	}
	asked := map[string]bool{}
	var mu sync.Mutex
	fetch := func(s Track) ([]Track, error) { // the radios are read at the same time
		mu.Lock()
		asked[s.Artist] = true
		mu.Unlock()
		var out []Track
		for i := 0; i < 30; i++ {
			out = append(out, rt(fmt.Sprintf("New%s-%d", s.Artist, i), "x"), rt("Known"+s.Artist, fmt.Sprint(i)))
		}
		return out, nil
	}
	known := []Track{}
	for i := 0; i < 30; i++ {
		known = append(known, rt(fmt.Sprintf("KnownSeed%d", i), "k"))
	}
	similar, fresh, _ := recommend(hist(h...), known, fetch)
	if len(asked) != recRadios || !asked["Seed29"] || !asked["Seed10"] || asked["Seed5"] {
		t.Fatalf("radios of %v", asked)
	}
	if len(similar) != recEach || len(fresh) != recEach {
		t.Fatalf("%d similar, %d new", len(similar), len(fresh))
	}
}

// a track counts after 30 s (or at its end), once; local files and repeats do not
func TestListenedGoesToHistory(t *testing.T) {
	m := testModel(t, "legacy", 120, 30)
	song := rt("A", "Song")
	m.queue, m.qIdx, m.playing = []Track{song, rt("B", "Short")}, 0, true
	m.Update(evProp{Name: "time-pos", Data: 10.0})
	if len(loadHistory()) != 0 {
		t.Fatal("10 s is not listened")
	}
	m.Update(evProp{Name: "time-pos", Data: 31.0})
	m.Update(evProp{Name: "time-pos", Data: 40.0})
	if h := loadHistory(); len(h) != 1 || h[0].Track.Title != "Song" {
		t.Fatalf("history %v", h)
	}
	m.qIdx, m.heard, m.dur = 1, false, 20
	m.Update(evProp{Name: "time-pos", Data: 19.5})
	if h := loadHistory(); len(h) != 2 {
		t.Fatal("a short track played to its end does not count")
	}
	if recordPlay(rt("B", "Short")) || recordPlay(Track{Title: "f", URL: "C:\\music\\f.mp3", Source: "local"}) {
		t.Fatal("a repeat or a local file was recorded")
	}
	m.cfg.NoRecs = true
	m.queue, m.qIdx, m.heard = []Track{rt("C", "Off")}, 0, false
	m.Update(evProp{Name: "time-pos", Data: 50.0})
	if len(loadHistory()) != 2 {
		t.Fatal("recorded with the recommendations off")
	}
}

func withRecs(m *model) {
	var a, b []Track
	for i := 0; i < 3; i++ {
		a = append(a, rt("Sim", fmt.Sprint("S", i)))
		b = append(b, rt(fmt.Sprint("New", i), "N"))
	}
	m.gotRecs(recsMsg{similar: a, fresh: b})
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// both lists sit at the bottom of the playlist column (the far end in Cyberpunk and
// Zen), opposite your playlists, in every style
func TestRecsAtTheBottom(t *testing.T) {
	for _, st := range uiStyles {
		t.Run(st.id, func(t *testing.T) {
			m := testModel(t, st.id, 150, 44)
			withRecs(m)
			ls := m.lists()
			if len(ls) != 4 || !strings.HasSuffix(ls[2].Name, " For you") || !strings.HasSuffix(ls[3].Name, " You may like") {
				t.Fatalf("lists: %v", ls)
			}
			plain := ansiRe.ReplaceAllString(m.View(), "")
			rows := strings.Split(plain, "\n")
			at := func(s string) (int, int) {
				for y, r := range rows {
					if x := strings.Index(r, s); x >= 0 {
						return y, x
					}
				}
				t.Fatalf("%q not drawn:\n%s", s, plain)
				return 0, 0
			}
			ry, rx := at("Road")
			fy, fx := at("For you")
			my, _ := at("You may like")
			if st.id == "cyber" || st.id == "zen" { // one line: they stand at its far end, apart
				if fy != ry || fx < rx+12 || my != fy {
					t.Fatalf("not at the far end: Road %d:%d, For you %d:%d", ry, rx, fy, fx)
				}
			} else if fy < ry+3 || my != fy+1 {
				t.Fatalf("not at the bottom: Road row %d, For you %d, may like %d", ry, fy, my)
			}
			// clicking it opens it
			m.View()
			for _, z := range m.zones {
				if z.id == "pl" && z.v == 3 {
					m.mouse(tea.MouseMsg{X: z.x0, Y: z.y0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
					break
				}
			}
			if m.curList() != m.recs.mayLike {
				t.Fatal("a click does not open it")
			}
		})
	}
}

// read-only: no deleting, no reordering, no dropping into them; adding a track to your
// playlist and ♥ twice (a copy) work; arrows walk from your playlists into them
func TestRecsAreReadOnly(t *testing.T) {
	m := testModel(t, "legacy", 120, 34)
	withRecs(m)
	m.focus = 0
	m.move(1)
	m.move(1)
	if m.curList() != m.recs.forYou {
		t.Fatal("arrows do not reach the recommendations")
	}
	m.focus = 1
	m.askDelete()
	if m.input == inConfirm || len(m.recs.forYou.Tracks) != 3 {
		t.Fatal("a recommended track can be deleted")
	}
	m.focus = 0
	m.askDelete()
	if m.input == inConfirm || len(m.lists()) != 4 {
		t.Fatal("the recommendation list can be deleted")
	}
	if m.dropTarget(2) != nil {
		t.Fatal("a track can be dropped into the recommendations")
	}
	m.focus, m.trCur = 1, 1
	m.openPicker()
	m.pickChosen(1)
	if road := m.lib.Playlists[1]; road.Tracks[len(road.Tracks)-1].Title != "S1" {
		t.Fatal("a recommended track cannot be added to Road")
	}
	m.doAction("like")
	m.doAction("like")
	if last := m.lib.Playlists[len(m.lib.Playlists)-1]; !strings.HasSuffix(last.Name, " For you") || len(last.Tracks) != 3 || m.isRec(last) {
		t.Fatalf("♥♥ did not save a copy: %+v", last)
	}
	// a new playlist goes above them, and the cursor goes to it
	m.lib.Playlists = append(m.lib.Playlists, &Playlist{Name: "Mine"})
	m.plCur = m.ownCount() - 1
	if m.curList().Name != "Mine" || m.lists()[len(m.lists())-1] != m.recs.mayLike {
		t.Fatal("the recommendations are not last")
	}
}

// the setting: off removes them (the cursor stays sane), on brings them back at the next tick
func TestRecsSetting(t *testing.T) {
	m := testModel(t, "legacy", 120, 34)
	withRecs(m)
	m.plCur = 3
	m.cfg.NoRecs = true
	m.recsOff()
	if len(m.lists()) != 2 || m.plCur != 1 {
		t.Fatalf("off: %d lists, cursor %d", len(m.lists()), m.plCur)
	}
	m.gotRecs(recsMsg{similar: []Track{rt("x", "y")}})
	if len(m.lists()) != 2 {
		t.Fatal("results came in while off")
	}
	m.cfg.NoRecs = false
	if cmd := m.refreshRecs(); cmd == nil {
		t.Fatal("turned on: no refresh")
	}
	if m.refreshRecs() != nil {
		t.Fatal("two refreshes at once")
	}
	// the settings row exists and toggles
	found := false
	for i, r := range m.setRows() {
		if r.kind == "recs" {
			found, m.setCur = true, i
		}
	}
	if !found {
		t.Fatal("no settings row")
	}
	m.recsLoading = false
	m.setChange(1)
	if !m.cfg.NoRecs {
		t.Fatal("the row does not toggle")
	}
}
