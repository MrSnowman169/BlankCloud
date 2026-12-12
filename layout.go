package main

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Style "custom" — the style constructor. The legacy panels (now playing,
// playlists, tracks) in the order and sizes you choose; the cover can be made
// smaller, put under the buttons or hidden, a column can be hidden, the status
// bar goes up or down. The editor (Settings → Style → Constructor) changes the
// screen you are looking at, so every change shows at once.

// LayoutConf is the "layout" part of config.json.
type LayoutConf struct {
	Order    []string `json:"order,omitempty"`     // columns left to right: now, pl, tr
	NowW     int      `json:"now_w,omitempty"`     // the now-playing column, % of the width
	PlW      int      `json:"pl_w,omitempty"`      // playlists, % of what the now column leaves
	Cover    int      `json:"cover,omitempty"`     // cover size, % of the most that fits
	CoverOff bool     `json:"cover_off,omitempty"` // no cover
	CoverLow bool     `json:"cover_low,omitempty"` // the cover under the buttons
	Hide     []string `json:"hide,omitempty"`      // hidden columns: pl, tr
}

const (
	layNowMin, layNowMax     = 25, 75
	layPlMin, layPlMax       = 20, 70
	layCoverMin, layCoverMax = 30, 100
)

var layColumns = []string{"now", "pl", "tr"}

// layObjects: what the editor can select, in the order Tab walks them
var layObjects = []string{"now", "cover", "pl", "tr", "bar"}

func defaultLayout() LayoutConf {
	return LayoutConf{Order: []string{"now", "pl", "tr"}, NowW: 40, PlW: 33, Cover: 100}
}

// layout: the saved layout with every value in range (an edited config.json can hold anything)
func (c *Config) layout() LayoutConf {
	l := defaultLayout()
	if c.Layout == nil {
		return l
	}
	s := *c.Layout
	if ok := len(s.Order) == len(layColumns); ok {
		for _, id := range layColumns {
			if !slices.Contains(s.Order, id) {
				ok = false
			}
		}
		if ok {
			l.Order = append([]string(nil), s.Order...)
		}
	}
	if s.NowW != 0 {
		l.NowW = clampInt(s.NowW, layNowMin, layNowMax)
	}
	if s.PlW != 0 {
		l.PlW = clampInt(s.PlW, layPlMin, layPlMax)
	}
	if s.Cover != 0 {
		l.Cover = clampInt(s.Cover, layCoverMin, layCoverMax)
	}
	l.CoverOff, l.CoverLow = s.CoverOff, s.CoverLow
	for _, h := range s.Hide {
		if (h == "pl" || h == "tr") && !slices.Contains(l.Hide, h) {
			l.Hide = append(l.Hide, h)
		}
	}
	return l
}

func clampInt(v, lo, hi int) int { return max(lo, min(hi, v)) }

func (l LayoutConf) hidden(id string) bool { return slices.Contains(l.Hide, id) }

// widths: the screen width of each column in l.Order (0 = hidden) for a window W cells wide
func (l LayoutConf) widths(W int) []int {
	pl, tr := !l.hidden("pl"), !l.hidden("tr")
	var nowW, plW, trW int
	switch {
	case !pl && !tr:
		nowW = W
	default:
		nowW = clampInt(W*l.NowW/100, 30, max(30, W-20))
		if pl && tr {
			nowW = clampInt(W*l.NowW/100, 30, max(30, W-34))
		}
		rest := W - nowW
		switch {
		case pl && tr:
			plW = clampInt(rest*l.PlW/100, 16, rest-16)
			trW = rest - plW
		case pl:
			plW = rest
		default:
			trW = rest
		}
	}
	out := make([]int, len(l.Order))
	for i, id := range l.Order {
		out[i] = map[string]int{"now": nowW, "pl": plW, "tr": trW}[id]
	}
	return out
}

// nowOpts: how panelNow draws the cover; zero value = as always
type nowOpts struct {
	coverPct int // the cover's size in % of the most that fits; 0 = 100
	coverOff bool
	coverLow bool
}

// viewCustom draws the "custom" style
func viewCustom(m *model, W, H int) string {
	if m.settings || m.help || m.karaoke {
		return m.viewLegacy(W) // the settings, the help and the karaoke keep the usual screen
	}
	l := m.cfg.layout()
	sel := ""
	if m.layEdit {
		sel = layObjects[m.laySel%len(layObjects)]
	}
	bodyH := H - 3
	m.nowOpt = nowOpts{coverPct: l.Cover, coverOff: l.CoverOff, coverLow: l.CoverLow}
	defer func() { m.nowOpt = nowOpts{} }()
	var cols []string
	x := 0
	for i, w := range l.widths(W) {
		if w == 0 {
			continue
		}
		switch l.Order[i] {
		case "now":
			title := "NOW PLAYING"
			if sel == "cover" {
				title += " · COVER"
			}
			m.addArea("vol", x, 0, w, H)
			cols = append(cols, box(title, m.panelNow(x+1, 2, w-2, bodyH-2), w, bodyH, sel == "now" || sel == "cover"))
		case "pl":
			m.plW = w
			m.addArea("pl", x, 0, w, H)
			cols = append(cols, box("PLAYLISTS", m.panelPlaylists(x+1, 2, w-2, bodyH-2), w, bodyH, layFocus(sel, "pl", m.focus == 0)))
		case "tr":
			m.addArea("tr", x, 0, w, H)
			title, lines := m.panelTracks(x+1, 2, w-2, bodyH-2)
			if pl := m.curList(); pl != nil && m.input != inAddTo {
				if d := listDur(pl.Tracks); d != "" && lipgloss.Width(title)+len(d)+8 < w {
					title += " · " + d
				}
			}
			cols = append(cols, box(title, lines, w, bodyH, layFocus(sel, "tr", m.focus == 1 || m.input == inAddTo)))
		}
		x += w
	}
	m.leftW = 0
	footer := m.viewFooter(W)
	if m.layEdit {
		footer = m.layoutFooter(W, l, sel)
	}
	return m.viewHeader(W) + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, cols...) + "\n" + footer
}

// layFocus: in the editor the selected column is lit, otherwise the focused one
func layFocus(sel, id string, focused bool) bool {
	if sel != "" {
		return sel == id
	}
	return focused
}

// layoutFooter: the two bottom rows while the editor is open
func (m *model) layoutFooter(W int, l LayoutConf, sel string) string {
	var val string
	switch sel {
	case "now":
		val = fmt.Sprintf("%d%%", l.NowW)
	case "pl", "tr":
		switch {
		case l.hidden(sel):
			val = T("lay.hidden")
		case l.hidden("pl") || l.hidden("tr"):
			val = T("lay.fill")
		case sel == "pl":
			val = fmt.Sprintf("%d%%", l.PlW)
		default:
			val = fmt.Sprintf("%d%%", 100-l.PlW)
		}
	case "cover":
		switch {
		case l.CoverOff:
			val = T("lay.hidden")
		case l.CoverLow:
			val = fmt.Sprintf("%d%% · %s", l.Cover, T("lay.low"))
		default:
			val = fmt.Sprintf("%d%% · %s", l.Cover, T("lay.high"))
		}
	case "bar":
		val = T("s.barBottom")
		if barTop {
			val = T("s.barTop")
		}
	}
	l1 := " " + stA.Bold(true).Render(T("lay.title")) + stDim.Render(" · ") + stB.Render(T("lay.o."+sel)) + stDim.Render(" · ") + stText.Render(val)
	keys := [][2]string{{"Tab ↑↓", T("lay.k.sel")}, {"←→", T("lay.k.move")}, {"+ −", T("lay.k.size")}, {"H", T("lay.k.hide")}, {"R", T("lay.k.reset")}, {"Enter", T("lay.k.done")}}
	var parts []string
	for _, k := range keys {
		parts = append(parts, stKey.Render(" "+k[0]+" ")+" "+stDim.Render(k[1]))
	}
	return trunc2(l1, W) + "\n" + trunc2(" "+strings.Join(parts, "  "), W)
}

// openLayoutEditor switches to the custom style and opens the editor on it
func (m *model) openLayoutEditor() {
	if m.cfg.Style != "custom" {
		m.cfg.Style = "custom"
	}
	if m.cfg.Layout == nil {
		l := defaultLayout()
		m.cfg.Layout = &l
	}
	m.cfg.Save()
	m.settings, m.help, m.karaoke = false, false, false
	m.layEdit, m.laySel = true, 0
}

// layoutKey: a key while the editor is open. Every change is saved at once.
func (m *model) layoutKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if k.Type == tea.KeyRunes && len(k.Runes) > 1 { // keys typed fast arrive together: one at a time
		for _, r := range k.Runes {
			if m.layEdit {
				m.layoutKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}
		}
		return m, nil
	}
	l := m.cfg.layout()
	sel := layObjects[m.laySel%len(layObjects)]
	n := len(layObjects)
	switch k.String() {
	case "esc", "enter", "q":
		m.layEdit = false
		m.setStatus(okMsg(T("lay.saved")))
		return m, nil
	case "tab", "down", "j":
		m.laySel = (m.laySel + 1) % n
		return m, nil
	case "shift+tab", "up":
		m.laySel = (m.laySel + n - 1) % n
		return m, nil
	case "left", "right":
		d := 1
		if k.String() == "left" {
			d = -1
		}
		l = l.move(sel, d)
		if sel == "bar" {
			barTop = !barTop
			m.cfg.BarTop = barTop
		}
	case "+", "=":
		l = l.resize(sel, 1)
	case "-", "_":
		l = l.resize(sel, -1)
	case "h", "H", " ", "р", "Р":
		l = l.toggle(sel)
	case "r", "R", "к", "К":
		l = defaultLayout()
	default:
		return m, nil
	}
	m.cfg.Layout = &l
	m.cfg.Save()
	return m, nil
}

// move: ←/→ on a column swaps it with its neighbour; on the cover it goes
// above or under the buttons
func (l LayoutConf) move(id string, d int) LayoutConf {
	if id == "cover" {
		l.CoverLow = !l.CoverLow
		return l
	}
	i := slices.Index(l.Order, id)
	if i < 0 {
		return l
	}
	j := i + d
	if j < 0 || j >= len(l.Order) {
		return l
	}
	o := append([]string(nil), l.Order...)
	o[i], o[j] = o[j], o[i]
	l.Order = o
	return l
}

// resize: +/− makes the selected object bigger or smaller
func (l LayoutConf) resize(id string, d int) LayoutConf {
	switch id {
	case "now":
		l.NowW = clampInt(l.NowW+5*d, layNowMin, layNowMax)
	case "pl":
		l.PlW = clampInt(l.PlW+5*d, layPlMin, layPlMax)
	case "tr":
		l.PlW = clampInt(l.PlW-5*d, layPlMin, layPlMax)
	case "cover":
		l.CoverOff = false
		l.Cover = clampInt(l.Cover+10*d, layCoverMin, layCoverMax)
	}
	return l
}

// toggle: H hides or shows the cover, the playlists or the tracks
func (l LayoutConf) toggle(id string) LayoutConf {
	switch id {
	case "cover":
		l.CoverOff = !l.CoverOff
	case "pl", "tr":
		if l.hidden(id) {
			l.Hide = slices.DeleteFunc(append([]string(nil), l.Hide...), func(s string) bool { return s == id })
		} else {
			l.Hide = append(append([]string(nil), l.Hide...), id)
		}
	}
	return l
}
