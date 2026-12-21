package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	AppName = "BlankCloud"
	utf8BOM = "\xef\xbb\xbf"
)

// AppVersion is set by the release build: -ldflags "-X main.AppVersion=1.2.3"
var AppVersion = "dev"

type Config struct {
	YouTubeAPIKey      string            `json:"youtube_api_key"`
	SoundCloudClientID string            `json:"soundcloud_client_id"`
	MpvPath            string            `json:"mpv_path,omitempty"`
	Volume             int               `json:"volume"`
	Style              string            `json:"style,omitempty"` // interface style: legacy (default) | static | custom | retro | cyber | zen | cosmos
	Theme              string            `json:"theme,omitempty"`
	Lang               string            `json:"lang,omitempty"`
	Custom             CustomTheme       `json:"custom_theme,omitempty"`
	Keys               map[string]string `json:"keys,omitempty"`               // action → key, only the changed ones
	SpinSpeed          float64           `json:"spin_speed,omitempty"`         // cover rotation ×0.1 … ×10 (0 = ×1)
	ShowJunk           bool              `json:"show_junk,omitempty"`          // keep previews / karaoke / duplicates in search
	NoRecs             bool              `json:"no_recs,omitempty"`            // no recommendations (recs.go) and no listening history
	SearchSrc          string            `json:"search_source,omitempty"`      // ytm | yt | sc | sp
	Repeat             int               `json:"repeat,omitempty"`             // 0 off · 1 all · 2 one · 3 then similar tracks (wave)
	SearchLimit        int               `json:"search_limit,omitempty"`       // tracks per search: 10 / 20 / 30 / 40, -1 = all (0 = 30)
	NoIntro            bool              `json:"no_intro,omitempty"`           // start animation off
	NoOutro            bool              `json:"no_outro,omitempty"`           // exit animation off
	NoAutoUpdate       bool              `json:"no_auto_update,omitempty"`     // don't download new versions at start-up (--update still works)
	LowPerf            bool              `json:"low_perf,omitempty"`           // no animations at all (spin, fades, intro / outro, visualizer)
	DiscordOff         bool              `json:"discord_off,omitempty"`        // hide "Listening to BlankCloud" in Discord (on by default)
	DiscordNoPhrases   bool              `json:"discord_no_phrases,omitempty"` // no random phrase under the status
	EQClassic          bool              `json:"eq_classic,omitempty"`         // old configs: true = classic equalizer
	EQMode             string            `json:"eq_mode,omitempty"`            // visualizer: classic | bars | orb (Pulsar, default)
	EQOn               bool              `json:"eq_on,omitempty"`              // sound equalizer on
	EQBands            []int             `json:"eq_bands,omitempty"`           // its five bands, dB (−12 … +12)
	Normalize          bool              `json:"normalize,omitempty"`          // even loudness between tracks (EBU R128, mpv's loudnorm)
	MPDOn              bool              `json:"mpd_on,omitempty"`             // answer mpd clients on 127.0.0.1 (mpdsrv.go)
	MPDPort            int               `json:"mpd_port,omitempty"`           // … on this port (0 = 6600)
	SeenVersion        string            `json:"seen_version,omitempty"`       // the version whose "what's new" window was shown
	NewsCleared        string            `json:"news_cleared,omitempty"`       // the update history is hidden up to this version (Settings → Clear the update history)
	KaraokeSize        int               `json:"karaoke_size,omitempty"`       // lyrics size 1…4 (0 = 3)
	ArtMode            int               `json:"art_mode,omitempty"`           // cover: 0 ASCII · 1 pixels
	LinkToken          string            `json:"link_token,omitempty"`         // phone link: the secret inside the QR code
	LinkPhone          string            `json:"link_phone,omitempty"`         // id of the one paired phone
	LinkPhoneName      string            `json:"link_phone_name,omitempty"`
	MusicDirs          []string          `json:"music_dirs,omitempty"` // LOC search: music folders (none = the system's Music folder)
	Subsonic           SubsonicConf      `json:"subsonic,omitempty"`   // SUB search: your Subsonic / Navidrome server
	Layout             *LayoutConf       `json:"layout,omitempty"`     // the style constructor (style "custom")
	BarTop             bool              `json:"bar_top,omitempty"`    // the player panel at the top of the window (--bar-top)
	SetupDone          bool              `json:"setup_done"`
}

// lowPerfOn mirrors cfg.LowPerf for code that has no config at hand (the tick, the visualizer)
var lowPerfOn bool

func dataDir() string {
	if d := os.Getenv("BLANKCLOUD_HOME"); d != "" { // separate profile (tests, portable use)
		os.MkdirAll(d, 0o755)
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	d := filepath.Join(base, "blankcloud")
	if _, err := os.Stat(d); os.IsNotExist(err) {
		// renamed from BlankName: keep the user's playlists and settings
		if _, err := os.Stat(filepath.Join(base, "blankname")); err == nil {
			os.Rename(filepath.Join(base, "blankname"), d)
		}
	}
	os.MkdirAll(d, 0o755)
	return d
}

func configPath() string { return filepath.Join(dataDir(), "config.json") }

func loadConfig() *Config {
	c := &Config{Volume: 70}
	if b, err := os.ReadFile(configPath()); err == nil {
		json.Unmarshal(bytes.TrimPrefix(b, []byte(utf8BOM)), c)
	}
	return c
}

// RecsOn: the recommendations are on (the default)
func (c *Config) RecsOn() bool { return c != nil && !c.NoRecs }

func (c *Config) Save() error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(configPath(), b, 0o600)
}

// ---------- first run wizard (plain console, before the TUI) ----------

func rgb(c [3]float64) string {
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", int(c[0]), int(c[1]), int(c[2]))
}

const (
	cBold = "\x1b[1m"
	cRst  = "\x1b[0m"
)

func cA() string    { return rgb(th.A) }
func cB() string    { return rgb(th.B) }
func cOK() string   { return rgb([3]float64{166, 240, 200}) }
func cGray() string { return rgb([3]float64{120, 130, 150}) }

// 3-row block font
var bigFont = map[rune][3]string{
	'B': {"█▀▄", "█▀▄", "▀▀░"}, 'L': {"█░░", "█░░", "▀▀▀"}, 'A': {"█▀█", "█▀█", "▀░▀"},
	'N': {"█▀█", "█░█", "▀░▀"}, 'K': {"█░█", "█▀▄", "▀░▀"}, 'C': {"█▀▀", "█░░", "▀▀▀"},
	'O': {"█▀█", "█░█", "▀▀▀"}, 'U': {"█░█", "█░█", "▀▀▀"}, 'D': {"█▀▄", "█░█", "▀▀░"},
}

func banner() {
	word := []rune("BLANKCLOUD")
	for row := 0; row < 3; row++ {
		var sb strings.Builder
		sb.WriteString(" ")
		for i, r := range word {
			t := float64(i) / float64(len(word)-1)
			sb.WriteString(rgb(lerp3(th.A, th.B, t)) + "░" + bigFont[r][row])
		}
		fmt.Println(sb.String() + cRst)
	}
	fmt.Println(cGray() + " ::: digital music terminal ::: v" + AppVersion + " ::: no ads ::: no bloat :::" + cRst)
	fmt.Println()
}

func ask(r *bufio.Reader, prompt string) string {
	fmt.Print(cOK() + " > " + cRst + prompt + ": ")
	s, _ := r.ReadString('\n')
	return strings.TrimSpace(s)
}

func askLang(r *bufio.Reader) string {
	fmt.Println(cBold + T("w.lang") + cRst)
	for i, n := range langNames {
		fmt.Printf("   %s%d%s  %s\n", cA(), i+1, cRst, n)
	}
	for {
		v := ask(r, "1 / 2 / 3  [Enter = "+map[string]string{"ru": "1", "uk": "2", "en": "3"}[systemLang()]+"]")
		switch strings.ToLower(v) {
		case "":
			return systemLang()
		case "1", "ru":
			return "ru"
		case "2", "uk", "ua":
			return "uk"
		case "3", "en":
			return "en"
		}
	}
}

func runSetup(c *Config) {
	enableVT()
	r := bufio.NewReader(os.Stdin)
	fmt.Print("\x1b[2J\x1b[H")
	banner()

	c.Lang = askLang(r)
	setLang(c.Lang)
	fmt.Print("\x1b[2J\x1b[H")
	banner()
	fmt.Println(cBold + T("w.first") + cRst)
	fmt.Println(cGray() + T("w.free") + cRst)
	fmt.Println(cGray() + Tf("w.where", configPath()) + cRst)
	fmt.Println(cGray() + T("w.again") + cRst)

	fmt.Println()
	fmt.Println(cB() + " [1/2] YOUTUBE DATA API KEY" + cRst + cGray() + T("w.ytTitle") + cRst)
	fmt.Println(T("w.yt"))
	fmt.Println(cGray() + T("w.ytNo") + cRst)
	if v := ask(r, "YouTube API key"); v != "" {
		c.YouTubeAPIKey = v
	}

	fmt.Println()
	fmt.Println(cB() + " [2/2] SOUNDCLOUD CLIENT ID" + cRst + cGray() + T("w.scTitle") + cRst)
	fmt.Println(T("w.sc"))
	if v := ask(r, "SoundCloud client_id"); v != "" {
		c.SoundCloudClientID = v
	}

	c.SetupDone = true
	if err := c.Save(); err != nil {
		fmt.Println(cB() + Tf("w.saveErr", err) + cRst)
	}

	// offer the terminal commands (skip if already installed)
	if !commandsInstalled() {
		fmt.Println()
		winr := ""
		if isWindows {
			winr = T("andWinR")
		}
		if v := strings.ToLower(ask(r, Tf("askInstall", winr))); v == "" || v == "y" || v == "yes" || v == "д" || v == "да" || v == "т" || v == "так" {
			installCommands()
		}
	}
	fmt.Println()
	checkDeps(true)
	fmt.Println(cOK() + T("w.done") + cRst)
	r.ReadString('\n')
}

var barTop bool // the player panel at the top of the window (--bar-top / bar_top)
