package main

import (
	"bufio"
	"net"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// SetNorm sends the filter with its label, and takes it out by the label
func TestSetNormCommands(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	p := &Player{conn: a}
	got := make(chan string, 2)
	go func() {
		sc := bufio.NewScanner(b)
		for sc.Scan() {
			got <- sc.Text()
		}
	}()
	p.SetNorm(true)
	if s := <-got; !strings.Contains(s, `"af","add","@bcnorm:lavfi=[loudnorm=I=-16`) {
		t.Fatalf("on: %s", s)
	}
	p.SetNorm(false)
	if s := <-got; s != `{"command":["af","remove","@bcnorm"]}` {
		t.Fatalf("off: %s", s)
	}
	var nilP *Player
	nilP.SetNorm(true) // no mpv: nothing happens
}

// the filter, exactly as the player sends it, evens out two tones 20 dB apart in a real mpv
func TestNormFilterInMpv(t *testing.T) {
	mpv, ffmpeg := findBin("mpv", ""), findBin("ffmpeg", "")
	if mpv == "" || ffmpeg == "" {
		t.Skip("needs mpv and ffmpeg")
	}
	dir := t.TempDir()
	lufs := func(f string) float64 {
		out, _ := exec.Command(ffmpeg, "-hide_banner", "-nostats", "-ss", "8", "-i", f, "-af", "ebur128", "-f", "null", "-").CombinedOutput()
		m := regexp.MustCompile(`(?m)^\s+I:\s+(-?[\d.]+) LUFS`).FindAllStringSubmatch(string(out), -1)
		if len(m) == 0 {
			t.Fatalf("no loudness for %s: %s", f, out)
		}
		v, _ := strconv.ParseFloat(m[len(m)-1][1], 64)
		return v
	}
	for _, gain := range []string{"-32dB", "-12dB"} {
		in, out := filepath.Join(dir, gain+".wav"), filepath.Join(dir, gain+"-norm.wav")
		if b, err := exec.Command(ffmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=f=440:d=20,volume="+gain, in).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, b)
		}
		if b, err := exec.Command(mpv, "--no-config", "--really-quiet", "--no-video", "--af=@bcnorm:lavfi=["+normFilter+"]", "--o="+out, in).CombinedOutput(); err != nil {
			t.Fatalf("mpv rejected the filter: %v %s", err, b)
		}
		if v := lufs(out); v < -17 || v > -15 {
			t.Errorf("%s: %.1f LUFS after the filter (want about -16, was %.1f)", gain, v, lufs(in))
		}
	}
}
