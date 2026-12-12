package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// CUE sheets: one big FLAC / WAV / APE / TTA image of a whole album plus an album.cue that
// says where each track starts. Every track of the sheet becomes a row of its own; mpv plays
// it as a piece of the image through its EDL protocol, so nothing is cut or re-encoded.

func isCueFile(p string) bool { return strings.EqualFold(filepath.Ext(p), ".cue") }

// segmentURL: what mpv opens for a piece of a file — "edl://%LEN%path,start[,length]".
// The %LEN% prefix keeps commas and other special characters of the path harmless.
func segmentURL(path string, start, end float64) string {
	s := fmt.Sprintf("edl://%%%d%%%s,%s", len(path), path, strconv.FormatFloat(start, 'f', 3, 64))
	if end > start {
		s += "," + strconv.FormatFloat(end-start, 'f', 3, 64)
	}
	return s
}

// cueText: the sheet as UTF-8. Sheets made on Windows are often in Windows-1251.
func cueText(b []byte) string {
	b = bytes.TrimPrefix(b, []byte(utf8BOM))
	if utf8.Valid(b) {
		return string(b)
	}
	if d, err := charmap.Windows1251.NewDecoder().Bytes(b); err == nil {
		return string(d)
	}
	return string(b)
}

// cueArgs splits `FILE "Album name.flac" WAVE` into its words, quotes keep spaces
func cueArgs(s string) []string {
	var out []string
	s = strings.TrimSpace(s)
	for s != "" {
		if s[0] == '"' {
			if j := strings.IndexByte(s[1:], '"'); j >= 0 {
				out = append(out, s[1:1+j])
				s = strings.TrimSpace(s[2+j:])
				continue
			}
			out = append(out, s[1:])
			break
		}
		j := strings.IndexAny(s, " \t")
		if j < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:j])
		s = strings.TrimSpace(s[j:])
	}
	return out
}

// cueTime: "mm:ss:ff" (75 frames a second) → seconds
func cueTime(s string) (float64, bool) {
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return 0, false
	}
	var n [3]int
	for i, x := range p {
		v, err := strconv.Atoi(x)
		if err != nil || v < 0 {
			return 0, false
		}
		n[i] = v
	}
	return float64(n[0]*60+n[1]) + float64(n[2])/75, true
}

// cueAudioFile: the file the sheet names, next to the sheet. Rippers often rename the image
// after the sheet was written ("album.wav" in the sheet, "album.flac" on disk).
func cueAudioFile(dir, name string) string {
	name = strings.ReplaceAll(name, `\`, string(filepath.Separator))
	p := name
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, name)
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	for ext := range audioExts {
		q := filepath.Join(filepath.Dir(p), base+"."+ext)
		if st, err := os.Stat(q); err == nil && !st.IsDir() {
			return q
		}
	}
	return ""
}

type cueTrack struct {
	title, performer string
	file             string // the audio file on disk ("" = not found)
	start            float64
	hasStart         bool
}

// parseCue reads a sheet; the tracks come with the file they live in. Files the sheet
// names but which are not on disk are left out.
func parseCue(path string) (album string, tracks []Track, files []string) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 1<<20 {
		return "", nil, nil
	}
	dir := filepath.Dir(path)
	var albumPerf, curFile string
	var list []cueTrack
	inTrack := false
	seenFile := map[string]bool{}
	for _, line := range strings.Split(cueText(b), "\n") {
		a := cueArgs(strings.TrimRight(line, "\r"))
		if len(a) < 2 {
			continue
		}
		switch strings.ToUpper(a[0]) {
		case "FILE":
			curFile = cueAudioFile(dir, a[1])
			if curFile != "" && !seenFile[curFile] {
				seenFile[curFile] = true
				files = append(files, curFile)
			}
		case "TRACK":
			inTrack = len(a) < 3 || strings.EqualFold(a[2], "AUDIO")
			if inTrack {
				list = append(list, cueTrack{file: curFile})
			}
		case "TITLE":
			if inTrack {
				list[len(list)-1].title = a[1]
			} else {
				album = a[1]
			}
		case "PERFORMER":
			if inTrack {
				list[len(list)-1].performer = a[1]
			} else {
				albumPerf = a[1]
			}
		case "INDEX":
			if inTrack && len(a) >= 3 && a[1] == "01" {
				if t, ok := cueTime(a[2]); ok {
					list[len(list)-1].start, list[len(list)-1].hasStart = t, true
				}
			}
		}
	}
	for i, c := range list {
		if c.file == "" || !c.hasStart {
			continue
		}
		end := 0.0 // the last track of a file plays to its end
		if i+1 < len(list) && list[i+1].file == c.file && list[i+1].hasStart && list[i+1].start > c.start {
			end = list[i+1].start
		}
		t := Track{Title: sanitize(c.title), Artist: sanitize(c.performer), URL: c.file, Source: "local", Start: c.start, End: end}
		if t.Title == "" {
			t.Title = Tf("cueTrack", i+1)
		}
		if t.Artist == "" {
			t.Artist = sanitize(albumPerf)
		}
		if end > 0 {
			t.Duration = int(end - c.start + 0.5)
		}
		tracks = append(tracks, t)
	}
	return sanitize(album), tracks, files
}
