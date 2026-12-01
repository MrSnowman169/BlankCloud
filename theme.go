package main

import (
	"fmt"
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

func applyTheme(name string) {
	th = themes[0]
	for _, t := range themes {
		if t.Name == name {
			th = t
		}
	}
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

func nextTheme() string {
	for i, t := range themes {
		if t.Name == th.Name {
			return themes[(i+1)%len(themes)].Name
		}
	}
	return themes[0].Name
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
