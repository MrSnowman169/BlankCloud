package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

const testCue = `REM GENRE Rock
PERFORMER "Кино"
TITLE "Группа крови"
FILE "Kino - Gruppa krovi.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Группа крови"
    INDEX 00 00:00:00
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Закрой за мной дверь, я ухожу"
    PERFORMER "Виктор Цой"
    INDEX 01 04:45:30
  TRACK 03 AUDIO
    TITLE "Война"
    INDEX 01 09:01:00
`

// the sheet names a .wav, the disk holds a .flac, the text is in Windows-1251
func TestParseCue(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "Kino - Gruppa krovi.flac")
	if err := os.WriteFile(img, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cp, err := charmap.Windows1251.NewEncoder().String(strings.ReplaceAll(testCue, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(dir, "album.cue")
	if err := os.WriteFile(sheet, []byte(cp), 0o644); err != nil {
		t.Fatal(err)
	}
	album, ts, files := parseCue(sheet)
	if album != "Группа крови" || len(files) != 1 || files[0] != img {
		t.Fatalf("album %q, files %q", album, files)
	}
	if len(ts) != 3 {
		t.Fatalf("%d tracks, want 3", len(ts))
	}
	if ts[0].Artist != "Кино" || ts[1].Artist != "Виктор Цой" || ts[1].Title != "Закрой за мной дверь, я ухожу" {
		t.Errorf("names: %+v", ts)
	}
	if ts[1].Start != 285.4 || ts[1].End != 541 || ts[1].Duration != 256 || ts[2].End != 0 {
		t.Errorf("times: %+v", ts)
	}
	if u := ts[1].PlayURL(); u != "edl://%"+itoa(len(img))+"%"+img+",285.400,255.600" {
		t.Errorf("PlayURL = %q", u)
	}
	if u := ts[2].PlayURL(); !strings.HasSuffix(u, ",541.000") {
		t.Errorf("last track PlayURL = %q", u)
	}
	if trackKey(ts[0]) == trackKey(ts[1]) {
		t.Error("two tracks of one image share a key")
	}

	// a folder lists the sheet's tracks in place of the image
	if err := os.WriteFile(filepath.Join(dir, "bonus.mp3"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	all := localTracks([]string{dir})
	if len(all) != 4 || all[0].Title != "Группа крови" || all[3].Title != "bonus" {
		t.Errorf("folder: %+v", all)
	}
	if p := localPlaylist([]string{sheet}); p == nil || p.Name != "Группа крови" || len(p.Tracks) != 3 {
		t.Errorf("localPlaylist(sheet) = %+v", p)
	}
}

// a sheet whose image is gone gives nothing, and the folder still plays what it has
func TestCueWithoutImage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.cue"), []byte(testCue), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.flac"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ts, _ := parseCue(filepath.Join(dir, "a.cue")); len(ts) != 0 {
		t.Errorf("tracks without an image: %+v", ts)
	}
	if ts := localTracks([]string{dir}); len(ts) != 1 || ts[0].Title != "x" {
		t.Errorf("folder: %+v", ts)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
