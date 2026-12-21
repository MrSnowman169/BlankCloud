package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// no two actions share a default key, in either layout, nor with an alias
func TestDefaultKeysDoNotClash(t *testing.T) {
	loadKeys(nil)
	seen := map[string]string{}
	for _, a := range actions {
		k := normKey(a.def)
		if other, ok := seen[k]; ok {
			t.Fatalf("%s and %s both on %q", other, a.id, a.def)
		}
		if act, ok := keyAliases[k]; ok && act != a.id {
			t.Fatalf("%s on %q, an alias of %s", a.id, a.def, act)
		}
		seen[k] = a.id
	}
	for key, want := range map[string]string{"b": "like", "и": "like", "f": "", "m": "download", "M": "shufflePl", "Ь": "shufflePl", "S": "downloadTrack", "u": "sendDownloads", "s": "shuffle"} {
		if got := keymap[normKey(key)]; got != want {
			t.Errorf("%q → %q, want %q", key, got, want)
		}
	}
}

// what people already changed stays theirs (2.20: ♥ moved F → B)
func TestCustomKeysSurviveNewDefaults(t *testing.T) {
	defer loadKeys(nil)
	cases := []struct {
		name   string
		custom map[string]string
		want   map[string]string // action → key after loading
	}{
		{"nothing changed", nil, map[string]string{"like": "b", "art": "x"}},
		{"like set by hand stays", map[string]string{"like": "f"}, map[string]string{"like": "f"}},
		{"like moved elsewhere stays", map[string]string{"like": "x", "art": "f"}, map[string]string{"like": "x", "art": "f", "": ""}},
		{"B taken by the user: like keeps F", map[string]string{"wave": "b"}, map[string]string{"wave": "b", "like": "f"}},
		{"B and F both taken: like has no key", map[string]string{"wave": "b", "art": "f"}, map[string]string{"wave": "b", "art": "f", "like": ""}},
		{"M given to wave before: download unbound, shufflePl on Shift+M", map[string]string{"wave": "m"}, map[string]string{"wave": "m", "download": "", "shufflePl": "M"}},
		{"Shift+M taken: shufflePl falls back to nothing (M is the download menu)", map[string]string{"wave": "M"}, map[string]string{"wave": "M", "shufflePl": "", "download": "m"}},
	}
	for _, c := range cases {
		loadKeys(c.custom)
		for act, key := range c.want {
			if act == "" {
				continue
			}
			if bindings[act] != key {
				t.Errorf("%s: %s on %q, want %q", c.name, act, bindings[act], key)
			}
		}
		seen := map[string]string{} // and never two actions on one key
		for _, a := range actions {
			if k := bindings[a.id]; k != "" {
				if o, ok := seen[k]; ok {
					t.Errorf("%s: %s and %s on %q", c.name, o, a.id, k)
				}
				seen[k] = a.id
			}
		}
		// saving keeps what was loaded (an unbound action is stored as "", which loads as the default again)
		loadKeys(customKeys())
		for act, key := range c.want {
			if act != "" && key != "" && bindings[act] != key {
				t.Errorf("%s after saving: %s on %q, want %q", c.name, act, bindings[act], key)
			}
		}
	}
}

// B likes the selected track in every style; the second B on an opened album saves it
func TestLikeOnB(t *testing.T) {
	for _, style := range []string{"legacy", "zen", "cyber", "retro", "cosmos"} {
		m := testModel(t, style, 120, 34)
		m.lib.Playlists = append(m.lib.Playlists, &Playlist{Name: "Other", Tracks: []Track{{Title: "Nine", Artist: "Z", URL: "u9"}}})
		m.plCur, m.focus, m.trCur = 2, 1, 0
		m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
		liked := m.lib.Playlists[0]
		if liked.Tracks[len(liked.Tracks)-1].Title != "Nine" {
			t.Fatalf("%s: B did not like the track", style)
		}
		n := len(liked.Tracks)
		m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
		if len(liked.Tracks) != n {
			t.Fatalf("%s: F still likes", style)
		}
	}
}
