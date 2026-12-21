package main

import (
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Settings screen (Z): interface style, theme, custom theme colors, language, key bindings.
// Every change is applied live and saved to config.json right away.

type setRow struct {
	kind string // hdr | theme | cmode | color | lang | key | reset
	id   string // header text key / color key / action id
}

func (m *model) setRows() []setRow {
	r := []setRow{{"hdr", "s.hStyle"}, {"style", ""}, {"layout", ""}, {"bar", ""}, {"hdr", "s.hTheme"}, {"theme", ""}, {"cmode", ""}}
	if m.cfg.Custom.Mode == "manual" {
		for _, k := range customColorKeys {
			r = append(r, setRow{"color", k})
		}
	} else {
		r = append(r, setRow{"color", "accent"})
	}
	r = append(r, setRow{"hdr", "s.hPlayer"}, setRow{"speed", ""}, setRow{"eq", ""}, setRow{"limit", ""}, setRow{"junk", ""}, setRow{"recs", ""}, setRow{"musicDir", ""},
		setRow{"intro", ""}, setRow{"outro", ""}, setRow{"update", ""}, setRow{"lowperf", ""})
	r = append(r, setRow{"hdr", "s.hEq"}, setRow{"norm", ""}, setRow{"mpd", ""}, setRow{"eqOn", ""}, setRow{"eqPreset", ""})
	for i := range eqFreqs {
		r = append(r, setRow{"eqBand", strconv.Itoa(i)})
	}
	r = append(r, setRow{"hdr", "s.hDiscord"}, setRow{"discord", ""}, setRow{"discordPh", ""})
	r = append(r, setRow{"hdr", "s.hLang"}, setRow{"lang", ""}, setRow{"hdr", "s.hKeys"})
	for _, a := range actions {
		r = append(r, setRow{"key", a.id})
	}
	r = append(r, setRow{"reset", ""}, setRow{"hdr", "s.hSystem"})
	r = append(r, setRow{"act", "news"}, setRow{"act", "newsClear"}, setRow{"act", "link"})
	if m.cfg.LinkPhone != "" {
		r = append(r, setRow{"act", "unlink"})
	}
	if isWindows {
		r = append(r, setRow{"act", "shortcut"})
	}
	if assocSupported() {
		r = append(r, setRow{"act", "assoc"})
	}
	return r
}

func (m *model) openSettings() {
	m.settings, m.help, m.capture, m.setEdit, m.pick = true, false, "", false, false
	if rows := m.setRows(); m.setCur <= 0 || m.setCur >= len(rows) || rows[m.setCur].kind == "hdr" {
		m.setCur = 1
	}
}

func (m *model) moveSet(d int) {
	rows := m.setRows()
	i := m.setCur
	for {
		i += d
		if i < 0 || i >= len(rows) {
			return
		}
		if rows[i].kind != "hdr" {
			m.setCur = i
			return
		}
	}
}

func (m *model) curSetRow() setRow {
	rows := m.setRows()
	m.setCur = max(0, min(len(rows)-1, m.setCur))
	return rows[m.setCur]
}

func (m *model) saveCfg() { m.cfg.Save() }

// colorValue returns the current #RRGGBB of an editable custom color
func (m *model) colorValue(id string) string {
	if id == "accent" {
		if m.cfg.Custom.Accent != "" {
			return strings.ToUpper(m.cfg.Custom.Accent)
		}
		return defaultAccent
	}
	return strings.ToUpper(themeColors(customTheme)[id])
}

func (m *model) applyCustom() {
	setCustomTheme(m.cfg.Custom)
	applyTheme("custom")
	m.cfg.Theme = "custom"
	m.saveCfg()
}

func (m *model) setColor(id, hex string) {
	if id == "accent" {
		m.cfg.Custom.Accent = hex
	} else {
		if m.cfg.Custom.Colors == nil {
			m.cfg.Custom.Colors = map[string]string{}
		}
		m.cfg.Custom.Colors[id] = hex
	}
	m.applyCustom()
	m.setStatus(okMsg(T("s.applied")))
}

// change: ←/→ on a row
func (m *model) setChange(d int) {
	switch m.curSetRow().kind {
	case "style":
		m.cfg.Style = stepStyle(m.cfg, d)
		m.saveCfg()
	case "theme":
		applyTheme(stepTheme(d))
		m.cfg.Theme = th.Name
		m.saveCfg()
	case "cmode":
		if m.cfg.Custom.Mode == "manual" {
			m.cfg.Custom.Mode = "auto"
		} else {
			m.cfg.Custom.Mode = "manual"
			if len(m.cfg.Custom.Colors) == 0 { // start from what auto mode picked
				m.cfg.Custom.Colors = themeColors(autoTheme(m.cfg.Custom.Accent))
			}
		}
		m.applyCustom()
	case "speed":
		m.cfg.SpinSpeed = stepSpeed(spinSpeed(m.cfg), d)
		m.saveCfg()
	case "junk":
		m.cfg.ShowJunk = !m.cfg.ShowJunk
		m.saveCfg()
	case "recs":
		m.cfg.NoRecs = !m.cfg.NoRecs
		m.saveCfg()
		if m.cfg.NoRecs {
			m.recsOff()
		} else {
			m.recsAt = time.Time{} // the next tick refreshes them
		}
	case "eq":
		m.cfg.EQMode, m.cfg.EQClassic = stepEQMode(eqMode(m.cfg), d), false
		m.saveCfg()
	case "limit":
		m.cfg.SearchLimit = stepLimit(searchLimit(m.cfg), d)
		m.saveCfg()
	case "intro":
		m.cfg.NoIntro = !m.cfg.NoIntro
		m.saveCfg()
	case "outro":
		m.cfg.NoOutro = !m.cfg.NoOutro
		m.saveCfg()
	case "update":
		m.cfg.NoAutoUpdate = !m.cfg.NoAutoUpdate
		m.saveCfg()
	case "discord":
		m.cfg.DiscordOff = !m.cfg.DiscordOff
		m.saveCfg()
	case "discordPh":
		m.cfg.DiscordNoPhrases = !m.cfg.DiscordNoPhrases
		m.saveCfg()
	case "lowperf":
		m.cfg.LowPerf = !m.cfg.LowPerf
		lowPerfOn = m.cfg.LowPerf
		m.saveCfg()
	case "bar":
		barTop = !barTop
		m.cfg.BarTop = barTop
		m.saveCfg()
	case "eqOn":
		m.cfg.EQOn = !m.cfg.EQOn
		m.applyEQ()
	case "mpd":
		m.cfg.MPDOn = !m.cfg.MPDOn
		m.saveCfg()
		if !m.cfg.MPDOn {
			stopMPD()
			m.setStatus(okMsg(T("mpdOff")))
		} else if err := startMPD(m.cfg, func(msg any) { prog.Send(msg) }); err != nil {
			m.cfg.MPDOn = false
			m.saveCfg()
			m.setStatus(errMsg(Tf("mpdFail", mpdPort(m.cfg), err.Error())))
		} else {
			m.setStatus(okMsg(Tf("mpdOn", mpdAddr())))
		}
	case "norm":
		m.cfg.Normalize = !m.cfg.Normalize
		m.saveCfg()
		if m.player != nil {
			m.player.SetNorm(m.cfg.Normalize)
		}
	case "eqPreset":
		cur := -1
		for i, p := range eqPresets {
			if p.id == eqPresetID(m.cfg) {
				cur = i
			}
		}
		p := eqPresets[((cur+d)%len(eqPresets)+len(eqPresets))%len(eqPresets)]
		m.cfg.EQBands, m.cfg.EQOn = append([]int(nil), p.bands[:]...), true
		m.applyEQ()
	case "eqBand":
		i, _ := strconv.Atoi(m.curSetRow().id)
		b := eqBands(m.cfg)
		b[i] = max(-eqMaxDB, min(eqMaxDB, b[i]+d))
		m.cfg.EQBands, m.cfg.EQOn = append([]int(nil), b[:]...), true
		m.applyEQ()
	case "lang":
		lang = ((lang+d)%len(langCodes) + len(langCodes)) % len(langCodes)
		m.cfg.Lang = langCodes[lang]
		m.saveCfg()
	}
}

// activate: Enter / click on the selected row
func (m *model) setActivate() {
	r := m.curSetRow()
	switch r.kind {
	case "style", "theme", "cmode", "lang", "speed", "junk", "recs", "eq", "limit", "intro", "outro", "update", "discord", "discordPh", "lowperf", "eqOn", "eqPreset", "bar", "norm", "mpd":
		m.setChange(1)
	case "layout":
		m.openLayoutEditor()
	case "eqBand": // Enter puts a band back to zero
		i, _ := strconv.Atoi(r.id)
		b := eqBands(m.cfg)
		b[i] = 0
		m.cfg.EQBands = append([]int(nil), b[:]...)
		m.applyEQ()
	case "color":
		m.openPick(r.id)
	case "key":
		m.capture = r.id
	case "musicDir":
		m.openMusicDirEdit()
	case "act":
		m.setAct(r.id)
	case "reset":
		loadKeys(nil)
		m.cfg.Keys = nil
		m.saveCfg()
		m.setStatus(okMsg(T("s.resetDone")))
	}
}

func (m *model) settingsKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	// waiting for the new key of an action
	if m.capture != "" {
		switch {
		case s == "esc":
		case fixedKeys[s]:
			m.setStatus(errMsg(T("s.keyFixed")))
			return m, nil
		default:
			key := normKey(s)
			sw := bind(m.capture, key)
			m.cfg.Keys = customKeys()
			m.saveCfg()
			msg := Tf("s.bound", T("a."+m.capture), keyLabel(key))
			if sw != "" {
				msg += " · " + Tf("s.swapped", T("a."+sw), keyLabel(bindings[sw]))
			}
			m.setStatus(okMsg(msg))
		}
		m.capture = ""
		return m, nil
	}
	if m.pick {
		m.pickKey(s)
		return m, nil
	}
	if m.setEdit && m.curSetRow().kind == "musicDir" { // typing the music folder
		m.musicDirKey(k)
		return m, nil
	}
	// typing a #RRGGBB color
	if m.setEdit {
		switch k.Type {
		case tea.KeyEsc:
			m.setEdit = false
		case tea.KeyEnter:
			if c, ok := parseHex(m.setBuf); ok {
				m.setEdit = false
				m.setColor(m.curSetRow().id, hexs(c))
			} else {
				m.setStatus(errMsg(T("s.badHex")))
			}
		case tea.KeyBackspace:
			if len(m.setBuf) > 0 {
				m.setBuf = m.setBuf[:len(m.setBuf)-1]
			}
		case tea.KeyCtrlU:
			m.setBuf = ""
		case tea.KeyRunes:
			for _, r := range k.Runes {
				if strings.ContainsRune("0123456789abcdefABCDEF#", r) && len(m.setBuf) < 7 {
					m.setBuf += strings.ToUpper(string(r))
				}
			}
		}
		return m, nil
	}
	switch s {
	case "esc":
		m.settings = false
	case "up":
		m.moveSet(-1)
	case "down":
		m.moveSet(1)
	case "pgup":
		for i := 0; i < 8; i++ {
			m.moveSet(-1)
		}
	case "pgdown":
		for i := 0; i < 8; i++ {
			m.moveSet(1)
		}
	case "left":
		m.setChange(-1)
	case "right":
		m.setChange(1)
	case "enter", " ":
		m.setActivate()
	default:
		switch n := normKey(s); {
		case n == "k":
			m.moveSet(-1)
		case n == "j":
			m.moveSet(1)
		case keymap[n] == "settings":
			m.settings = false
		case keymap[n] == "quit":
			m.settings = false
			return m, m.quit()
		}
	}
	return m, nil
}

func (m *model) settingsMouse(z zone, ok bool, d int) {
	if d != 0 {
		m.setEdit = false // the text typed belongs to the row it was opened on
		m.moveSet(d)
		return
	}
	if m.pick {
		if ok && z.id == "pick" {
			if x, y := z.v%100, z.v/100; x == m.pickX && y == m.pickY { // a second click on the same cell takes it
				m.pickKey("enter")
			} else {
				m.pickX, m.pickY = x, y
			}
		}
		return
	}
	if ok && (z.id == "setL" || z.id == "setR") {
		m.setCur, m.capture, m.setEdit = z.v, "", false
		if z.id == "setL" {
			m.setChange(-1)
		} else {
			m.setChange(1)
		}
		return
	}
	if !ok || z.id != "set" {
		return
	}
	if z.v == m.setCur {
		m.setActivate()
	} else if m.setRows()[z.v].kind != "hdr" {
		m.setCur, m.capture, m.setEdit = z.v, "", false
	}
}

func (m *model) viewSettings(bx, w, h int) string {
	return box("SETTINGS", m.panelSettings(bx+1, 2, w-2, h-2), w, h, true)
}

// panelSettings: the settings list with its two hint lines for an area iw × ph
// cells whose first cell is at screen (x, py). Scrolls by itself, registers the
// click zones ("set"); the area it sits in must be declared with addArea("set", …).
func (m *model) panelSettings(x, py, iw, ph int) []string {
	if m.pick {
		return m.panelPick(x, py, iw, ph)
	}
	rows := m.setRows()
	view := ph - 2 // minus the hint lines
	m.setOff = scroll(m.setCur, m.setOff, view)
	lw := min(28, iw/2)
	cur := stB.Render("█")
	var lines []string
	for i := m.setOff; i < len(rows) && len(lines) < view; i++ {
		r := rows[i]
		y := py + len(lines)
		if r.kind == "hdr" {
			lines = append(lines, " "+stB.Bold(true).Render(G.Dia+" "+T(r.id)))
			continue
		}
		m.addZone(x, y, iw, 1, "set", i, "")
		label, value := "", ""
		switch r.kind {
		case "style":
			label, value = T("s.style"), "‹ "+curStyle(m.cfg).name+" ›"
		case "layout":
			label, value = T("s.layout"), T("s.layoutOpen")
		case "theme":
			label, value = T("s.theme"), "‹ "+th.Name+" ›"
		case "cmode":
			mode := T("s.auto")
			if m.cfg.Custom.Mode == "manual" {
				mode = T("s.manual")
			}
			label, value = T("s.custom"), "‹ "+mode+" ›"
		case "color":
			hex := m.colorValue(r.id)
			label = T("s.c." + r.id)
			if m.setEdit && i == m.setCur {
				value = stText.Render(m.setBuf) + cur + stDim.Render("  Enter · Esc")
			} else {
				c, _ := parseHex(hex)
				value = lipgloss.NewStyle().Foreground(hexc(c)).Render("███") + " " + stText.Render(hex)
			}
		case "lang":
			label, value = T("s.lang"), "‹ "+langNames[lang]+" ›"
		case "speed":
			label, value = T("s.speed"), "‹ ×"+strconv.FormatFloat(spinSpeed(m.cfg), 'f', -1, 64)+" ›"
		case "junk":
			v := T("s.on")
			if m.cfg.ShowJunk {
				v = T("s.off")
			}
			label, value = T("s.junk"), "‹ "+v+" ›"
		case "recs":
			v := T("s.on")
			if m.cfg.NoRecs {
				v = T("s.off")
			}
			label, value = T("s.recs"), "‹ "+v+" ›"
		case "eq":
			label, value = T("s.eq"), "‹ "+T("s.eq."+eqMode(m.cfg))+" ›"
		case "limit":
			v := strconv.Itoa(searchLimit(m.cfg))
			if searchLimit(m.cfg) < 0 {
				v = T("s.limitAll")
			}
			label, value = T("s.limit"), "‹ "+v+" ›"
		case "musicDir":
			label, value = T("s.musicDir"), m.musicDirValue(m.setEdit && i == m.setCur, iw-3-lw)
		case "intro", "outro":
			off := m.cfg.NoIntro
			if r.kind == "outro" {
				off = m.cfg.NoOutro
			}
			v := T("s.animOn")
			if curStyle(m.cfg).anim != nil { // one greeting / farewell, drawn in that style
				v = T("s.animOnStyle")
			}
			if off {
				v = T("s.animOff")
			}
			if curStyle(m.cfg).still { // the Static style has none
				v = T("s.animOff") + " (Static)"
			}
			label, value = T("s."+r.kind), "‹ "+v+" ›"
		case "update":
			v := T("s.updOn")
			if m.cfg.NoAutoUpdate {
				v = T("s.animOff")
			}
			label, value = T("s.update"), "‹ "+v+" ›"
		case "discord":
			v := T("s.discOn")
			if m.cfg.DiscordOff {
				v = T("s.animOff")
			}
			label, value = T("s.discord"), "‹ "+v+" ›"
		case "discordPh":
			v := T("s.discPhOn")
			if m.cfg.DiscordNoPhrases {
				v = T("s.animOff")
			}
			label, value = T("s.discPh"), "‹ "+v+" ›"
		case "bar":
			v := T("s.barBottom")
			if barTop {
				v = T("s.barTop")
			}
			label, value = T("s.bar"), "‹ "+v+" ›"
		case "lowperf":
			v := T("s.animOff")
			if m.cfg.LowPerf {
				v = T("s.lowperfOn")
			}
			label, value = T("s.lowperf"), "‹ "+v+" ›"
		case "eqOn":
			v := T("s.animOff")
			if m.cfg.EQOn {
				v = T("s.swOn")
			}
			label, value = T("s.eqOn"), "‹ "+v+" ›"
		case "mpd":
			v := T("s.animOff")
			if a := mpdAddr(); m.cfg.MPDOn && a != "" {
				v = Tf("s.mpdOn", a)
			}
			label, value = T("s.mpd"), "‹ "+v+" ›"
		case "norm":
			v := T("s.animOff")
			if m.cfg.Normalize {
				v = T("s.normOn")
			}
			label, value = T("s.norm"), "‹ "+v+" ›"
		case "eqPreset":
			label, value = T("s.eqPreset"), "‹ "+T("s.eqp."+eqPresetID(m.cfg))+" ›"
		case "eqBand":
			bi, _ := strconv.Atoi(r.id)
			label, value = "  "+eqFreqLabel(eqFreqs[bi]), eqSlider(eqBands(m.cfg)[bi], m.cfg.EQOn)
		case "key":
			label = T("a." + r.id)
			if m.capture == r.id {
				value = stB.Render(T("s.pressKey"))
			} else {
				if i == m.setCur {
					value = stKey.Render(" " + keyLabel(bindings[r.id]) + " ")
				} else {
					value = stA.Render(" " + keyLabel(bindings[r.id]))
				}
			}
		case "reset":
			label = T("s.reset")
		case "act":
			label, value = T("s.act."+r.id), stDim.Render("Enter")
			if r.id == "link" && m.cfg.LinkPhone != "" {
				value = stPlay.Render(G.Star+" "+trunc(m.cfg.LinkPhoneName, 24)) + stDim.Render(" · Enter")
			}
		}
		if strings.HasPrefix(value, "‹ ") && strings.HasSuffix(value, " ›") {
			// "‹ value ›" split in two: a click on the ‹ half goes back, on the › half forward
			vx, vw := x+2+lw+1, lipgloss.Width(value)
			m.addZone(vx, y, vw/2, 1, "setL", i, "")
			m.addZone(vx+vw/2, y, vw-vw/2, 1, "setR", i, "")
		}
		mark, lst := "  ", stText
		if i == m.setCur {
			mark, lst = stA.Render(G.Arrow+" "), stA.Bold(true)
		}
		if !strings.Contains(value, "\x1b") {
			value = stText.Render(value)
		}
		lines = append(lines, mark+lst.Render(pad(trunc(label, lw), lw))+" "+value)
	}
	for len(lines) < view {
		lines = append(lines, "")
	}
	hint := T("s.hint")
	switch {
	case m.capture != "":
		hint = T("s.hintKey")
	case m.setEdit && m.curSetRow().kind == "musicDir":
		hint = T("s.hintDir")
	case m.setEdit:
		hint = T("s.hintHex")
	}
	credit := "Made by MrSnowman"
	lines = append(lines, stDim.Render(" "+trunc(hint, iw-2)), stDeep(strings.Repeat(" ", max(0, (iw-len(credit))/2)))+grad(credit, th.C, th.B))
	return lines
}

// setAct runs a one-shot action row of the settings (Enter / click)
func (m *model) setAct(id string) {
	switch id {
	case "news":
		m.news, m.newsAll = true, true
	case "newsClear":
		if len(changelog) > 0 {
			m.cfg.NewsCleared = changelog[0].ver
			m.saveCfg()
		}
		m.setStatus(T("news.cleared"))
		m.news, m.newsAll = true, true
	case "link":
		m.openLink()
	case "unlink":
		m.unlinkPhone()
		m.moveSet(-1)
	case "assoc":
		if err := associateAudio(); err != nil {
			m.setStatus(errMsg(T("s.assocErr") + ": " + err.Error()))
		} else if isWindows {
			m.setStatus(okMsg(T("s.assocWin")))
		} else {
			m.setStatus(okMsg(T("s.assocDone")))
		}
	case "shortcut":
		if err := desktopShortcut(); err != nil {
			m.setStatus(errMsg(T("s.shortcutErr") + ": " + err.Error()))
		} else {
			m.setStatus(okMsg(T("s.shortcutDone")))
		}
	}
}
