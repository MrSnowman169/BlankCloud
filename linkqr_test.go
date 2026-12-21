package main

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// O on the pairing screen: the big QR picture in its own window; the code to type is
// whole; closing the screen removes the picture (2.20, after the pristenskiiMichail fork)
func TestLinkBigQR(t *testing.T) {
	m := testModel(t, "legacy", 70, 20) // too small for the QR in cells
	m.cfg.LinkToken = "tok-" + strings.Repeat("x", 60)
	m.linkScreen, m.linkOpened = true, time.Now().Add(-time.Second)
	plain := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(m.View(), "")
	if !strings.Contains(plain, "press O") || !strings.Contains(strings.ReplaceAll(strings.ReplaceAll(plain, " ", ""), "\n", ""), strings.ReplaceAll(linkURL(m.cfg), " ", "")) {
		t.Fatalf("the hint or the whole code is missing:\n%s", plain)
	}
	var opened string
	old := openImage
	defer func() { openImage = old }()
	openImage = func(p string) error { opened = p; return nil }
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("щ")}) // O in the Russian layout
	if !m.linkScreen || opened == "" || m.linkNotice != "" {
		t.Fatalf("O: screen %v opened %q notice %q", m.linkScreen, opened, m.linkNotice)
	}
	data, err := os.ReadFile(opened)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() < 500 {
		t.Fatalf("not a big PNG: %v %v", err, img)
	}
	openImage = func(string) error { return errors.New("no viewer") }
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	if !strings.Contains(m.View(), "type the code by hand") {
		t.Fatal("the failure is not told")
	}
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if m.linkScreen {
		t.Fatal("another key does not close")
	}
	if _, err := os.Stat(opened); !os.IsNotExist(err) {
		t.Fatal("the picture with the secret stays on disk")
	}
}
