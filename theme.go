package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"golang.org/x/text/unicode/norm"
)

// ---------------- color themes ----------------

type Theme struct {
	Name            string
	A, B, C         [3]float64 // gradient stops: accent, second accent, deep accent
	Text, Dim, Deep string
	Play            string
	Back            [3]float64 // tint of the cover's back side
}

var themes = []Theme{
	{Name: "chrome", // Y2K frosted chrome: ice blue + lilac + steel
		A: [3]float64{143, 211, 255}, B: [3]float64{198, 180, 255}, C: [3]float64{111, 134, 166},
		Text: "#DCE2EA", Dim: "#6C7689", Deep: "#2C3240", Play: "#A6F0C8", Back: [3]float64{120, 110, 190}},
	{Name: "aqua", // iMac G3 / Frutiger Aero
		A: [3]float64{64, 196, 204}, B: [3]float64{150, 226, 120}, C: [3]float64{60, 120, 170},
		Text: "#E6F3F5", Dim: "#5F7F88", Deep: "#22343A", Play: "#C8F0A0", Back: [3]float64{40, 120, 140}},
	{Name: "sunset", // pastel peach + rose
		A: [3]float64{255, 180, 140}, B: [3]float64{255, 140, 180}, C: [3]float64{170, 120, 200},
		Text: "#F2E6E8", Dim: "#8A7680", Deep: "#3A2E35", Play: "#FFD98C", Back: [3]float64{160, 80, 110}},
	{Name: "mono", // greyscale, like an old LCD
		A: [3]float64{225, 225, 225}, B: [3]float64{160, 160, 160}, C: [3]float64{95, 95, 95},
		Text: "#E0E0E0", Dim: "#7A7A7A", Deep: "#333333", Play: "#FFFFFF", Back: [3]float64{80, 80, 80}},
	{Name: "neon",
		A: [3]float64{0, 255, 240}, B: [3]float64{255, 60, 220}, C: [3]float64{60, 124, 255},
		Text: "#C8D2E6", Dim: "#5A6488", Deep: "#2A2F55", Play: "#B4FF3C", Back: [3]float64{150, 40, 140}},
	// darker, quieter palettes (2.15): muted accents and deep panels for dark terminals at night
	{Name: "midnight", // ink blue + violet
		A: [3]float64{120, 160, 240}, B: [3]float64{170, 140, 240}, C: [3]float64{60, 70, 110},
		Text: "#C4CBE8", Dim: "#5A6290", Deep: "#1C2033", Play: "#9AD7A0", Back: [3]float64{40, 48, 96}},
	{Name: "forest", // moss + dry grass
		A: [3]float64{120, 200, 140}, B: [3]float64{200, 190, 110}, C: [3]float64{60, 100, 70},
		Text: "#D3DCCB", Dim: "#5E6E5A", Deep: "#1D2620", Play: "#E8C872", Back: [3]float64{40, 80, 50}},
	{Name: "ember", // embers in the dark: amber + brick
		A: [3]float64{240, 140, 80}, B: [3]float64{220, 100, 100}, C: [3]float64{120, 60, 50},
		Text: "#E8D8CC", Dim: "#7A6058", Deep: "#2A1C18", Play: "#F4D06F", Back: [3]float64{120, 50, 30}},
	{Name: "abyss", // deep water: teal + sea blue
		A: [3]float64{70, 200, 200}, B: [3]float64{90, 140, 225}, C: [3]float64{30, 80, 100},
		Text: "#C8E0E4", Dim: "#4E6E78", Deep: "#10242A", Play: "#7FE3B0", Back: [3]float64{20, 70, 90}},
	{Name: "void", // for pure black (OLED) screens: bright accents, almost black panels
		A: [3]float64{200, 130, 255}, B: [3]float64{90, 220, 255}, C: [3]float64{80, 60, 120},
		Text: "#E6E6F0", Dim: "#5C5C70", Deep: "#16161E", Play: "#5CFFB0", Back: [3]float64{70, 40, 110}},
}

var (
	th                                     Theme
	stA, stB, stText, stDim, stPlay        lipgloss.Style
	stSel, stSelDim, stKey, stBtn, stBtnOn lipgloss.Style
	stDeepS                                lipgloss.Style
	stBold                                 = lipgloss.NewStyle().Bold(true)
	colRed                                 = lipgloss.Color("#E8667A")
	colOrange                              = lipgloss.Color("#F0A060")
	colGreen                               = lipgloss.Color("#5FD38A")
)

func hexc(c [3]float64) lipgloss.Color {
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", int(c[0]), int(c[1]), int(c[2])))
}

// ---------------- custom theme ----------------
// "custom" is the 6th theme in the T rotation. Auto mode builds the whole palette
// from one accent color; manual mode takes every color from the user.

type CustomTheme struct {
	Mode   string            `json:"mode,omitempty"`   // "auto" (default) | "manual"
	Accent string            `json:"accent,omitempty"` // #RRGGBB
	Colors map[string]string `json:"colors,omitempty"` // manual: a, b, c, text, dim, deep, play, back
}

// editable colors of the manual mode, in the order the settings screen shows them
var customColorKeys = []string{"a", "b", "c", "text", "dim", "deep", "play", "back"}

const defaultAccent = "#9F8CFF"

var customTheme Theme

func allThemes() []Theme { return append(append([]Theme(nil), themes...), customTheme, adaptedTheme) }

func setCustomTheme(ct CustomTheme) {
	auto := autoTheme(ct.Accent)
	if ct.Mode != "manual" {
		customTheme = auto
		return
	}
	t := auto
	pick := func(k string, fallback [3]float64) [3]float64 {
		if c, ok := parseHex(ct.Colors[k]); ok {
			return c
		}
		return fallback
	}
	t.A, t.B, t.C, t.Back = pick("a", auto.A), pick("b", auto.B), pick("c", auto.C), pick("back", auto.Back)
	t.Text = hexs(pick("text", mustHex(auto.Text)))
	t.Dim = hexs(pick("dim", mustHex(auto.Dim)))
	t.Deep = hexs(pick("deep", mustHex(auto.Deep)))
	t.Play = hexs(pick("play", mustHex(auto.Play)))
	customTheme = t
}

// themeColors returns the 8 colors of a theme as #RRGGBB, keyed like customColorKeys
func themeColors(t Theme) map[string]string {
	return map[string]string{"a": hexs(t.A), "b": hexs(t.B), "c": hexs(t.C), "back": hexs(t.Back),
		"text": t.Text, "dim": t.Dim, "deep": t.Deep, "play": t.Play}
}

// autoTheme derives a harmonious palette for a dark terminal from one accent
func autoTheme(accent string) Theme {
	rgb, ok := parseHex(accent)
	if !ok {
		rgb, _ = parseHex(defaultAccent)
	}
	h, s, l := rgbToHSL(rgb)
	s = math.Max(0.35, s)
	l = math.Min(0.8, math.Max(0.62, l)) // readable on a dark background
	return Theme{
		Name: "custom",
		A:    hslToRGB(h, s, l),
		B:    hslToRGB(h+40, s*0.9, math.Min(0.82, l+0.03)),
		C:    hslToRGB(h-20, s*0.55, 0.47),
		Text: hexs(hslToRGB(h, 0.18, 0.9)),
		Dim:  hexs(hslToRGB(h, 0.14, 0.52)),
		Deep: hexs(hslToRGB(h, 0.22, 0.2)),
		Play: hexs(hslToRGB(h+150, 0.55, 0.76)),
		Back: hslToRGB(h-20, s*0.5, 0.35),
	}
}

func parseHex(s string) ([3]float64, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 { // #abc → #aabbcc
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, false
	}
	var r, g, b int
	if _, err := fmt.Sscanf(strings.ToLower(s), "%02x%02x%02x", &r, &g, &b); err != nil {
		return [3]float64{}, false
	}
	return [3]float64{float64(r), float64(g), float64(b)}, true
}

func mustHex(s string) [3]float64 { c, _ := parseHex(s); return c }

func hexs(c [3]float64) string { return string(hexc(c)) }

func rgbToHSL(c [3]float64) (h, s, l float64) {
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

func hslToRGB(h, s, l float64) [3]float64 {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 360
	s = math.Max(0, math.Min(1, s))
	if s == 0 {
		return [3]float64{l * 255, l * 255, l * 255}
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	f := func(t float64) float64 {
		t = math.Mod(t+1, 1)
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return [3]float64{math.Round(f(h+1.0/3) * 255), math.Round(f(h) * 255), math.Round(f(h-1.0/3) * 255)}
}

func applyTheme(name string) {
	t := themes[0]
	for _, x := range allThemes() {
		if x.Name == name {
			t = x
		}
	}
	setTheme(t)
}

// setTheme makes t the current theme and rebuilds every style from it
func setTheme(t Theme) {
	th = t
	dark := lipgloss.Color("#0B0E14")
	stA = lipgloss.NewStyle().Foreground(hexc(th.A))
	stB = lipgloss.NewStyle().Foreground(hexc(th.B))
	stText = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Text))
	stDim = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Dim))
	stDeepS = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Deep))
	stPlay = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Play)).Bold(true)
	stSel = lipgloss.NewStyle().Foreground(dark).Background(hexc(th.A)).Bold(true)
	stSelDim = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Text)).Background(lipgloss.Color(th.Deep))
	stKey = lipgloss.NewStyle().Foreground(dark).Background(hexc(th.B)).Bold(true)
	stBtn = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Text)).Background(lipgloss.Color(th.Deep))
	stBtnOn = lipgloss.NewStyle().Foreground(dark).Background(lipgloss.Color(th.Play)).Bold(true)
	coverBack = th.Back
}

func nextTheme() string { return stepTheme(1) }

func stepTheme(d int) string {
	all := allThemes()
	for i, t := range all {
		if t.Name == th.Name {
			return all[((i+d)%len(all)+len(all))%len(all)].Name
		}
	}
	return all[0].Name
}

func stDeep(s string) string { return stDeepS.Render(s) }

// ---------------- glyphs ----------------
// The classic Windows console (cmd.exe / conhost) uses fonts like Consolas that
// lack many symbols, and an unknown glyph can break the column math. There we
// fall back to the WGL4 / CP437 set, which every console font has.

type Glyphs struct {
	TL, TR, BL, BR, H, V   string
	Dia, Fill, Empty, Knob string
	VolOn, VolOff          string
	Arrow, Search, Note    string
	Play, Pause, Stop, Dot string
	Star, Err, Prev, Next  string
	Shuf, Rep, Logo, Busy  string
	Wave                   string
	EQ                     []rune
	Spin                   []string
}

var G Glyphs

var legacyConsole bool

func initGlyphs() {
	legacyConsole = isLegacyConsole() || os.Getenv("BLANKCLOUD_COMPAT") == "1"
	if legacyConsole {
		G = Glyphs{TL: "┌", TR: "┐", BL: "└", BR: "┘", H: "─", V: "│",
			Dia: "♦", Fill: "═", Empty: "─", Knob: "♦", VolOn: "█", VolOff: "░",
			Arrow: "►", Search: "»", Note: "♫", Play: "►", Pause: "║", Stop: "■", Dot: "•",
			Star: "*", Err: "!", Prev: "◄◄", Next: "►►", Shuf: "↔", Rep: "∞", Wave: "≈", Logo: "▄▀ BlankCloud ▀▄", Busy: "~",
			EQ: []rune(" ░▒▓█"), Spin: []string{"|", "/", "-", "\\"}}
		return
	}
	G = Glyphs{TL: "╭", TR: "╮", BL: "╰", BR: "╯", H: "─", V: "│",
		Dia: "◆", Fill: "━", Empty: "─", Knob: "◆", VolOn: "▮", VolOff: "▯",
		Arrow: "▸", Search: "⌕", Note: "♫", Play: "▶", Pause: "❚❚", Stop: "■", Dot: "●",
		Star: "✦", Err: "✖", Prev: "◀◀", Next: "▶▶", Shuf: "⇄", Rep: "↻", Wave: "≈", Logo: "◢◤ BlankCloud ◢◤", Busy: "⟳",
		EQ: []rune("▁▂▃▄▅▆▇█"), Spin: []string{"◐", "◓", "◑", "◒"}}
}

// ---------------- text sanitizing ----------------

var keepSym = map[rune]bool{'♥': true, '♫': true, '♪': true, '★': true, '☆': true, '♦': true}

// sanitize makes titles safe for every terminal: composes "е + ̈" into "ё",
// drops invisible marks (LRM, ZWJ, variation selectors), combining accents
// and emoji, which terminals disagree on the width of.
func sanitize(s string) string {
	s = norm.NFC.String(s)
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == 0xA0:
			r = ' '
		case r < 32 || r == 0x7f:
			continue
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
			continue
		case r > 0xFFFF, r >= 0x2600 && r <= 0x27BF && !keepSym[r], r >= 0x2B00 && r <= 0x2BFF, r >= 0xE000 && r <= 0xF8FF:
			continue
		}
		if r == ' ' {
			if space {
				continue
			}
			space = true
		} else {
			space = false
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func init() { runewidth.DefaultCondition.EastAsianWidth = false }
