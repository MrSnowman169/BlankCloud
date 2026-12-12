//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// a folder dragged into the macOS Terminal arrives as "…/1994\ -\ Korn"
func TestEscapedSpacesInPath(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Korn", "1994 - Korn")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "01 - Blind.flac"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	escaped := filepath.Join(root, "Korn") + `/1994\ -\ Korn`
	for _, in := range []string{album, `"` + album + `"`, escaped, `"` + escaped + `"`, escaped + " "} {
		if p, ok := pathExists(in); !ok || p != album {
			t.Errorf("pathExists(%q) = %q, %v; want %q", in, p, ok, album)
		}
		if p := localPlaylist([]string{in}); p == nil || len(p.Tracks) != 1 || p.Name != "1994 - Korn" {
			t.Errorf("localPlaylist(%q) = %+v; want one track in \"1994 - Korn\"", in, p)
		}
	}
}

// a real backslash in a file name still works: the name as given wins
func TestBackslashInNameKept(t *testing.T) {
	root := t.TempDir()
	odd := filepath.Join(root, `a\ b.flac`)
	if err := os.WriteFile(odd, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, ok := pathExists(odd); !ok || p != odd {
		t.Errorf("pathExists(%q) = %q, %v", odd, p, ok)
	}
}

func TestMissingPaths(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "a.flac")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(root, "nope", "b.flac")
	if got := missingPaths([]string{f, gone}); len(got) != 1 || got[0] != gone {
		t.Errorf("missingPaths = %q; want only %q", got, gone)
	}
	if p := localPlaylist([]string{gone}); p != nil {
		t.Errorf("localPlaylist of a missing path = %+v; want nil", p)
	}
}

func TestLooksLikePath(t *testing.T) {
	for _, s := range []string{"/home/me/Music", "~/Музыка", "./a.flac", "../x", `C:\Music`, "d:/m", "file:///x", `"/q w"`} {
		if !looksLikePath(s) {
			t.Errorf("looksLikePath(%q) = false", s)
		}
	}
	for _, s := range []string{"AC/DC", "korn blind", "Korn/1994", "lofi", "c:"} {
		if looksLikePath(s) {
			t.Errorf("looksLikePath(%q) = true", s)
		}
	}
}
