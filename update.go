package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Automatic updates. The newest GitHub release is downloaded, its SHA-256 is
// checked against SHA256SUMS.txt, and the file replaces the running binary.
// Playlists and settings live in dataDir(), which an update never touches.

const updateRepo = "MrSnowman169/BlankCloud"

var (
	updateAPI    = "https://api.github.com/repos/" + updateRepo + "/releases/latest" // var: tests point it at a fake server
	updateClient = &http.Client{Timeout: 90 * time.Second}
)

type updateInfo struct {
	Version string // "1.00"
	Bin     string // download url of this system's binary
	Sums    string // download url of SHA256SUMS.txt
}

// versionNewer reports whether a is a higher version than b: "1.00" > "0.5.0".
// Numbers are compared part by part, so 1.10 > 1.9 and 1.00 == 1.0. A pre-release
// ("2.15-beta") sits below its release ("2.15") and above everything before it ("2.14"):
// a beta is never "updated" back to the last stable release.
func versionNewer(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < max(len(pa), len(pb)); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	sa, sb := preRelease(a), preRelease(b)
	switch {
	case sa == sb:
		return false
	case sa == "": // 2.15 > 2.15-beta
		return true
	case sb == "":
		return false
	}
	return sa > sb // 2.15-rc > 2.15-beta (alphabetical, as most projects name them)
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

// preRelease: "2.15-beta" → "beta", "2.15" → ""
func preRelease(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexByte(v, '+'); i >= 0 { // build metadata does not count
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		return strings.ToLower(v[i+1:])
	}
	return ""
}

// assetName is the release file for this system, e.g. blankcloud-windows-amd64.exe
func assetName() string {
	n := "blankcloud-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	return n
}

// fetchUpdate asks GitHub for the latest (non-pre-release) version.
func fetchUpdate() (*updateInfo, error) {
	req, err := http.NewRequest("GET", updateAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "BlankCloud")
	resp, err := updateClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	info := &updateInfo{Version: strings.TrimPrefix(rel.Tag, "v")}
	want := assetName()
	for _, a := range rel.Assets {
		switch a.Name {
		case want:
			info.Bin = a.URL
		case "SHA256SUMS.txt":
			info.Sums = a.URL
		}
	}
	if info.Bin == "" || info.Sums == "" {
		return nil, fmt.Errorf("release %s has no %s", rel.Tag, want)
	}
	return info, nil
}

// applyUpdate downloads the new binary, checks its hash, and swaps it in for the
// file self. A running .exe can't be overwritten but it can be renamed.
func applyUpdate(info *updateInfo, self string) error {
	sums, err := httpBytes(info.Sums)
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == assetName() {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return fmt.Errorf("no checksum for %s", assetName())
	}

	tmp := self + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	if err := download(info.Bin, io.MultiWriter(f, h)); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		os.Remove(tmp)
		return fmt.Errorf("checksum mismatch")
	}

	os.Remove(self + ".old")
	if err := os.Rename(self, self+".old"); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, self); err != nil {
		os.Rename(self+".old", self) // put the old one back
		return err
	}
	return nil
}

// refreshCommands makes the installed blankcloud / bcd follow the new file:
// on Windows bcd is a hard link to the old binary, so the new one re-links it.
func refreshCommands(self string) {
	if commandsInstalled() {
		exec.Command(self, "--install").Run()
	}
}

// installNewest is applyUpdate for the running program plus the command refresh
func installNewest(info *updateInfo) error {
	self := selfPath()
	if self == "" {
		return fmt.Errorf("os.Executable failed")
	}
	if err := applyUpdate(info, self); err != nil {
		return err
	}
	refreshCommands(self)
	return nil
}

// cleanupUpdate removes what the last update left behind (the old binary is
// locked while it runs, so this happens on the next start).
func cleanupUpdate() {
	if self := selfPath(); self != "" {
		os.Remove(self + ".old")
		os.Remove(self + ".new")
	}
}

func httpBytes(url string) ([]byte, error) {
	var b bytes.Buffer
	if err := download(url, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func download(url string, dst io.Writer) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "BlankCloud")
	resp, err := updateClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	_, err = io.Copy(dst, resp.Body)
	return err
}

// autoUpdate runs in the background at start-up and reports through send.
// Network problems are silent: the player must not complain about them.
func autoUpdate(send func(string)) {
	info, err := fetchUpdate()
	if err != nil || !versionNewer(info.Version, AppVersion) {
		return
	}
	send(Tf("updating", info.Version))
	if err := installNewest(info); err != nil {
		send(Tf("updateFail", err))
		return
	}
	send(Tf("updated", info.Version))
}

// updateNow is the --update command: check, download and report in the console.
func updateNow() {
	if AppVersion == "dev" {
		fmt.Println(cGray() + T("updateDev") + cRst)
		return
	}
	fmt.Println(cGray() + T("updateChecking") + cRst)
	info, err := fetchUpdate()
	if err != nil {
		fmt.Println(cB() + Tf("updateFail", err) + cRst)
		return
	}
	if !versionNewer(info.Version, AppVersion) {
		fmt.Println(cOK() + Tf("updateNo", AppVersion) + cRst)
		return
	}
	if err := installNewest(info); err != nil {
		fmt.Println(cB() + Tf("updateFail", err) + cRst)
		return
	}
	fmt.Println(cOK() + Tf("updated", info.Version) + cRst)
}
