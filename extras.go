package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Added in v2.13: the sound equalizer, the color palette of the accent color and
// the "what's new" window with the history of the last updates.

// ---------------- the equalizer ----------------

// eqFreqs: the five bands, the same as in the phone app
var eqFreqs = []int{60, 230, 910, 3600, 14000}

const eqMaxDB = 12

type eqPreset struct {
	id    string
	bands [5]int
}

var eqPresets = []eqPreset{
	{"flat", [5]int{0, 0, 0, 0, 0}},
	{"bass", [5]int{7, 4, 0, 0, 0}},
	{"vocal", [5]int{-2, 0, 4, 3, 0}},
	{"treble", [5]int{0, 0, 0, 4, 7}},
	{"rock", [5]int{5, 2, -2, 3, 5}},
}

func eqBands(cfg *Config) [5]int {
	var b [5]int
	for i := range b {
		if i < len(cfg.EQBands) {
			b[i] = max(-eqMaxDB, min(eqMaxDB, cfg.EQBands[i]))
		}
	}
	return b
}

// eqPresetID: the preset the bands match, "custom" when none does
func eqPresetID(cfg *Config) string {
	b := eqBands(cfg)
	for _, p := range eqPresets {
		if p.bands == b {
			return p.id
		}
	}
	return "custom"
}

// SetEQ puts the sound equalizer into mpv's filter chain, or takes it out
func (p *Player) SetEQ(on bool, bands [5]int) {
	if p == nil {
		return
	}
	flat := true
	top := 0
	for _, g := range bands {
		if g != 0 {
			flat = false
		}
		top = max(top, g)
	}
	if !on || flat {
		p.send("af", "remove", "@bceq")
		return
	}
	var parts []string
	if top > 0 { // room for the boost, so that loud music does not clip
		parts = append(parts, fmt.Sprintf("volume=%.1fdB", -float64(top)*0.5))
	}
	for i, g := range bands {
		if g != 0 {
			parts = append(parts, fmt.Sprintf("equalizer=f=%d:t=o:w=1.7:g=%d", eqFreqs[i], g))
		}
	}
	p.send("af", "add", "@bceq:lavfi=["+strings.Join(parts, ",")+"]")
}

// normFilter: loudness normalization to −16 LUFS (EBU R128), the level of most streaming
// services. Quiet and loud tracks end up equally loud; loudnorm works at 192 kHz inside,
// aresample brings it back. Checked: tones 20 dB apart both come out at −16.0 LUFS.
const normFilter = "loudnorm=I=-16:TP=-1.5:LRA=11,aresample=48000"

// SetNorm puts the loudness normalization into mpv's filter chain, or takes it out
func (p *Player) SetNorm(on bool) {
	if p == nil {
		return
	}
	if !on {
		p.send("af", "remove", "@bcnorm")
		return
	}
	p.send("af", "add", "@bcnorm:lavfi=["+normFilter+"]")
}

func (m *model) applyEQ() {
	m.saveCfg()
	if m.player != nil {
		m.player.SetEQ(m.cfg.EQOn, eqBands(m.cfg))
	}
}

func eqFreqLabel(hz int) string {
	if hz >= 1000 {
		return strconv.FormatFloat(float64(hz)/1000, 'f', -1, 64) + " kHz"
	}
	return strconv.Itoa(hz) + " Hz"
}

// eqSlider: ────────●──── +4 dB
func eqSlider(g int, on bool) string {
	const half = 6
	pos := half + int(math.Round(float64(g)*half/eqMaxDB))
	var sb strings.Builder
	for i := 0; i <= half*2; i++ {
		switch {
		case i == pos:
			if on {
				sb.WriteString(stA.Bold(true).Render("●"))
			} else {
				sb.WriteString(stDim.Render("●"))
			}
		case on && ((i > half && i < pos) || (i < half && i > pos)):
			sb.WriteString(stB.Render("━"))
		case i == half:
			sb.WriteString(stDim.Render("┼"))
		default:
			sb.WriteString(stDeep("─"))
		}
	}
	return sb.String() + " " + stText.Render(fmt.Sprintf("%+d dB", g))
}

// ---------------- the palette ----------------

const (
	pickW = 36 // hues across
	pickH = 12 // shades down: white → the pure color → black
)

// pickColor: the color under the cell (x, y) of the palette
func pickColor(x, y int) [3]float64 {
	h := float64(x) / pickW
	s, v := 1.0, 1.0
	mid := (pickH - 1) / 2
	if y < mid {
		s = float64(y+1) / float64(mid+1)
	} else if y > mid {
		v = 1 - float64(y-mid)/float64(pickH-mid)
	}
	r, g, b := hsv(h, s, v)
	return [3]float64{float64(r), float64(g), float64(b)}
}

func (m *model) openPick(id string) {
	m.pick, m.pickID = true, id
	// start at the cell closest to the current color
	cur, _ := parseHex(m.colorValue(id))
	best := math.MaxFloat64
	for y := 0; y < pickH; y++ {
		for x := 0; x < pickW; x++ {
			c := pickColor(x, y)
			d := (c[0]-cur[0])*(c[0]-cur[0]) + (c[1]-cur[1])*(c[1]-cur[1]) + (c[2]-cur[2])*(c[2]-cur[2])
			if d < best {
				best, m.pickX, m.pickY = d, x, y
			}
		}
	}
}

// pickKey: the keys while the palette is open; false = not handled here
func (m *model) pickKey(s string) bool {
	switch s {
	case "esc":
		m.pick = false
	case "left", "h":
		m.pickX = (m.pickX + pickW - 1) % pickW
	case "right", "l":
		m.pickX = (m.pickX + 1) % pickW
	case "up", "k":
		m.pickY = max(0, m.pickY-1)
	case "down", "j":
		m.pickY = min(pickH-1, m.pickY+1)
	case "enter", " ":
		m.pick = false
		m.setColor(m.pickID, hexs(pickColor(m.pickX, m.pickY)))
	case "#": // type the exact color instead
		m.pick = false
		m.setEdit, m.setBuf = true, m.colorValue(m.pickID)
	default:
		return false
	}
	return true
}

// panelPick: the palette in place of the settings list
func (m *model) panelPick(x, py, iw, ph int) []string {
	cw := 1
	if iw >= pickW*2+6 {
		cw = 2 // wide panels: square cells
	}
	left := max(1, (iw-pickW*cw)/2)
	lines := []string{" " + stB.Bold(true).Render(G.Dia+" "+T("s.c."+m.pickID)), ""}
	for y := 0; y < pickH && len(lines) < ph-5; y++ {
		var sb strings.Builder
		sb.WriteString(strings.Repeat(" ", left))
		for xx := 0; xx < pickW; xx++ {
			c := pickColor(xx, y)
			cell := strings.Repeat(" ", cw)
			st := lipgloss.NewStyle().Background(hexc(c))
			if xx == m.pickX && y == m.pickY { // the cursor: a mark in the opposite brightness
				ink := [3]float64{0, 0, 0}
				if c[0]*0.3+c[1]*0.59+c[2]*0.11 < 110 {
					ink = [3]float64{255, 255, 255}
				}
				mark := "◆"
				if cw == 2 {
					mark = "◆ "
				}
				cell, st = mark, st.Foreground(hexc(ink)).Bold(true)
			}
			sb.WriteString(st.Render(cell))
			m.addZone(x+left+xx*cw, py+len(lines), cw, 1, "pick", y*100+xx, "")
		}
		lines = append(lines, sb.String())
	}
	sel := pickColor(m.pickX, m.pickY)
	lines = append(lines, "",
		strings.Repeat(" ", left)+lipgloss.NewStyle().Foreground(hexc(sel)).Render("██████")+"  "+stText.Bold(true).Render(strings.ToUpper(hexs(sel)))+
			stDim.Render("   "+T("s.pickWas")+" ")+lipgloss.NewStyle().Foreground(hexc(mustHex(m.colorValue(m.pickID)))).Render("██")+" "+stDim.Render(m.colorValue(m.pickID)))
	for len(lines) < ph-2 {
		lines = append(lines, "")
	}
	lines = lines[:max(0, ph-2)]
	credit := "Made by MrSnowman"
	return append(lines, stDim.Render(" "+trunc(T("s.hintPick"), iw-2)), stDeep(strings.Repeat(" ", max(0, (iw-len(credit))/2)))+grad(credit, th.C, th.B))
}

// ---------------- what's new ----------------

type relNote struct {
	ver   string
	items [3][]string // ru, uk, en
}

// changelog: the last releases, the newest first. Only the first three are shown.
var changelog = []relNote{
	{ver: "2.20", items: [3][]string{
		{
			"Рекомендации внизу плейлистов: «Для тебя» — в стиле последних 20 прослушанных, «Может понравиться» — новые исполнители (выключаются в настройках)",
			"Скачивание треков и плейлистов: M — меню, Shift+S — трек сразу; по два одновременно, без повторов",
			"Офлайн: скачанный трек играет из файла из любого плейлиста; меню «Мои загрузки»",
			"U — передать загрузки на телефон по Wi-Fi вместе с плейлистами",
			"Клики в Now Playing и караоке: трек — в списке, артист — его страница, плейлист — очередь; Esc назад",
			"Страница артиста сразу показывает его треки из библиотеки, пока грузится дискография",
			"Esc «назад» помнит позицию в обоих столбцах и фокус",
			"Крупный QR-код привязки в отдельном окне (O); привязка пропускает VPN, Hamachi, Docker, VirtualBox",
			"Лайк теперь на B (был F); изменённые тобой клавиши не трогаются",
			"Девять пунктов выше пришли из форка pristenskiiMichail — спасибо!",
			"Subsonic / Navidrome: листай библиотеку сервера — исполнители, альбомы, плейлисты (Enter в пустом поиске SUB)",
			"Плейлисты мышкой: перетаскивай треки, кидай их на другой плейлист, удаляй средней кнопкой",
			"Перемешать сам плейлист: Shift+M или кнопка в окне выбора плейлиста (с подтверждением)",
			"Ровная громкость между треками: Настройки → Звук",
			"Сервер mpd: mpc, ncmpcpp и виджеты управляют BlankCloud (Настройки → Звук)",
			"Папку с музыкой для LOC можно выбрать в настройках",
			"Адаптивная тема берёт цвет из случайного места обложки: меняется даже внутри альбома",
			"Панель статуса и клавиш наверху работает и в стиле Zen",
			"Установщики проверяют, что mpv действительно встал, и знают Void, Gentoo, Solus и Nix",
		},
		{
			"Рекомендації внизу плейлистів: «Для тебе» — у стилі останніх 20 прослуханих, «Може сподобатися» — нові виконавці (вимикаються в налаштуваннях)",
			"Завантаження треків і плейлистів: M — меню, Shift+S — трек одразу; по два одночасно, без повторів",
			"Офлайн: завантажений трек грає з файлу з будь-якого плейлиста; меню «Мої завантаження»",
			"U — передати завантаження на телефон через Wi-Fi разом із плейлистами",
			"Кліки в Now Playing і караоке: трек — у списку, виконавець — його сторінка, плейлист — черга; Esc назад",
			"Сторінка виконавця одразу показує його треки з бібліотеки, поки вантажиться дискографія",
			"Esc «назад» пам'ятає позицію в обох стовпцях і фокус",
			"Великий QR-код прив'язки в окремому вікні (O); прив'язка пропускає VPN, Hamachi, Docker, VirtualBox",
			"Лайк тепер на B (був F); змінені тобою клавіші не чіпаються",
			"Дев'ять пунктів вище прийшли з форку pristenskiiMichail — дякуємо!",
			"Subsonic / Navidrome: гортай бібліотеку сервера — виконавці, альбоми, плейлисти (Enter у порожньому пошуку SUB)",
			"Плейлисти мишкою: перетягуй треки, кидай їх на інший плейлист, видаляй середньою кнопкою",
			"Перемішати сам плейлист: Shift+M або кнопка у вікні вибору плейлиста (з підтвердженням)",
			"Рівна гучність між треками: Налаштування → Звук",
			"Сервер mpd: mpc, ncmpcpp і віджети керують BlankCloud (Налаштування → Звук)",
			"Теку з музикою для LOC можна вибрати в налаштуваннях",
			"Адаптивна тема бере колір із випадкового місця обкладинки: змінюється навіть усередині альбому",
			"Панель статусу і клавіш угорі працює і в стилі Zen",
			"Інсталятори перевіряють, що mpv справді встав, і знають Void, Gentoo, Solus і Nix",
		},
		{
			"Recommendations under the playlists: \"For you\" in the style of your last 20 tracks, \"You may like\" by new artists (off in the settings)",
			"Download tracks and playlists: M opens the menu, Shift+S the track at once; two at a time, nothing twice",
			"Offline: a downloaded track plays from its file from any playlist; \"My downloads\"",
			"U sends the downloads to the phone over Wi-Fi, playlists included",
			"Clicks in Now Playing and karaoke: the track in its list, the artist's page, the queue; Esc goes back",
			"The artist page shows their tracks from your library at once, while the discography loads",
			"Esc \"back\" remembers both columns and the focus",
			"A big pairing QR code in its own window (O); pairing skips VPN, Hamachi, Docker, VirtualBox",
			"Like is on B now (was F); keys you changed are left alone",
			"The nine items above come from the fork of pristenskiiMichail — thank you!",
			"Subsonic / Navidrome: browse the server's library — artists, albums, playlists (Enter in an empty SUB search)",
			"Playlists by mouse: drag tracks, drop them on another playlist, delete with the middle button",
			"Shuffle a playlist itself: Shift+M or the button in the playlist picker (asks first)",
			"Even loudness between tracks: Settings → Sound",
			"mpd server: mpc, ncmpcpp and widgets control BlankCloud (Settings → Sound)",
			"The music folder for LOC can be chosen in the settings",
			"The adapted theme takes its color from a random spot of the cover: it changes even within an album",
			"The status and key bar on top works in the Zen style too",
			"The installers check that mpv really got installed, and know Void, Gentoo, Solus and Nix",
		},
	}},
	{ver: "2.15", items: [3][]string{
		{
			"Стиль Static: двигается только визуализатор, без анимаций",
			"Конструктор стиля: двигай и меняй размер колонок и обложки, всё видно сразу (Настройки → Стиль)",
			"CUE-листы: образ альбома со своим .cue играет по трекам",
			"Поиск LOC по твоей папке с музыкой (--music-dir)",
			"Свой сервер Subsonic / Navidrome как источник SUB (blankcloud --subsonic)",
			"Панель статуса и клавиш можно поставить наверх: --bar-top или Настройки → Стиль",
			"Пять новых тёмных тем: midnight, forest, ember, abyss, void",
			"macOS: папка, перетащенная в Терминал, открывается; на несуществующий путь плеер так и говорит",
			"Сборка для 32-битного Linux",
		},
		{
			"Стиль Static: рухається лише візуалізатор, без анімацій",
			"Конструктор стилю: пересувай і змінюй розмір колонок та обкладинки, усе видно одразу (Налаштування → Стиль)",
			"CUE-листи: образ альбому зі своїм .cue грає по треках",
			"Пошук LOC по твоїй теці з музикою (--music-dir)",
			"Свій сервер Subsonic / Navidrome як джерело SUB (blankcloud --subsonic)",
			"Панель статусу і клавіш можна поставити нагору: --bar-top або Налаштування → Стиль",
			"П'ять нових темних тем: midnight, forest, ember, abyss, void",
			"macOS: тека, перетягнута в Термінал, відкривається; на шлях, якого немає, плеєр так і каже",
			"Збірка для 32-бітного Linux",
		},
		{
			"The Static style: nothing moves but the visualizer",
			"The style constructor: move and resize the columns and the cover, every change shows at once (Settings → Style)",
			"CUE sheets: an album image with its .cue plays track by track",
			"LOC search through your music folder (--music-dir)",
			"Your own Subsonic / Navidrome server as the SUB source (blankcloud --subsonic)",
			"The status and key bar can sit on top: --bar-top or Settings → Style",
			"Five new dark themes: midnight, forest, ember, abyss, void",
			"macOS: a folder dragged into Terminal opens; a path that does not exist now says so",
			"A build for 32-bit Linux",
		},
	}},
	{ver: "2.14", items: [3][]string{
		{
			"Перенос плейлистов с компьютера на телефон снова работает",
			"Стрелки ‹ › в настройках нажимаются мышкой: левая половина — назад, правая — вперёд",
			"Новый трек больше не остаётся на паузе, если прошлый был остановлен",
			"Мелкие исправления",
		},
		{
			"Перенесення плейлистів з комп'ютера на телефон знову працює",
			"Стрілки ‹ › у налаштуваннях натискаються мишею: ліва половина — назад, права — вперед",
			"Новий трек більше не лишається на паузі, якщо попередній було зупинено",
			"Дрібні виправлення",
		},
		{
			"Moving playlists from the computer to the phone works again",
			"The ‹ › arrows in the settings take mouse clicks: the left half goes back, the right half forward",
			"A new track no longer stays paused when the last one was paused",
			"Small fixes",
		},
	}},
	{ver: "2.13", items: [3][]string{
		{
			"Приложение для Android — BlankCloud-mobile: свой плеер, пульт и караоке-экран",
			"Новые стили интерфейса: Retro, Cyberpunk, Zen, Cosmos",
			"Эквалайзер звука: Настройки → Эквалайзер",
			"Свои аудиофайлы: bcd трек.flac или папка, обложка из тегов",
		},
		{
			"Застосунок для Android — BlankCloud-mobile: свій плеєр, пульт і караоке-екран",
			"Нові стилі інтерфейсу: Retro, Cyberpunk, Zen, Cosmos",
			"Еквалайзер звуку: Налаштування → Еквалайзер",
			"Свої аудіофайли: bcd трек.flac або папка, обкладинка з тегів",
		},
		{
			"An Android app — BlankCloud-mobile: a player of its own, a remote and a karaoke screen",
			"New interface styles: Retro, Cyberpunk, Zen, Cosmos",
			"A sound equalizer: Settings → Equalizer",
			"Your own audio files: bcd track.flac or a folder, the cover from the tags",
		},
	}},
}

func verNum(v string) string { return strings.TrimPrefix(strings.TrimSpace(v), "v") }

// checkNews: once after an update, the window with what the new version brought.
// A patch release without notes of its own (2.13.1) shows nothing to those who saw 2.13.
func (m *model) checkNews(fresh bool) {
	cur := verNum(AppVersion)
	seen := verNum(m.cfg.SeenVersion)
	if cur == "dev" || cur == "" || seen == cur {
		return
	}
	m.cfg.SeenVersion = cur
	m.saveCfg()
	if fresh || len(changelog) == 0 { // a new install has nothing to compare with
		return
	}
	if n := changelog[0].ver; versionNewer(n, seen) && !versionNewer(n, cur) {
		m.news, m.newsAll = true, false
	}
}

// newsHistory: the releases of the update history — the last three, without those cleared in the settings
func (m *model) newsHistory() []relNote {
	var out []relNote
	for _, n := range changelog {
		if len(out) == 3 || (m.cfg.NewsCleared != "" && !versionNewer(n.ver, m.cfg.NewsCleared)) {
			break
		}
		out = append(out, n)
	}
	return out
}

// viewNews: the window itself — after an update the newest release, from the settings the last three
func (m *model) viewNews(W, H int) string {
	notes := changelog[:1]
	if m.newsAll {
		notes = m.newsHistory()
	}
	bw := min(W-4, 76)
	var body []string
	for k, n := range notes {
		if k > 0 {
			body = append(body, "")
		}
		body = append(body, " "+grad("BlankCloud "+n.ver, th.A, th.B))
		for _, it := range n.items[lang] {
			for j, ln := range wrapText(it, bw-8) {
				mark := "   "
				if j == 0 {
					mark = " " + stPlay.Render(G.Dia) + " "
				}
				body = append(body, " "+mark+stText.Render(ln))
			}
		}
	}
	title := T("news.title")
	if m.newsAll {
		title = T("news.history")
	}
	if len(notes) == 0 {
		body = append(body, " "+stDim.Render(T("news.empty")))
	}
	body = append([]string{""}, body...)
	if room := H - 5; len(body) > room && room > 3 { // taller than the window: what fits, and how much more
		more := 0
		for _, l := range body[room-1:] {
			if strings.Contains(l, G.Dia) {
				more++
			}
		}
		body = append(body[:room-1], " "+stDim.Render(Tf("news.more", more)))
	}
	body = append(body, "", " "+stDim.Render(T("news.close")))
	card := strings.Split(box(title, body, bw, len(body)+2, true), "\n")
	top := max(0, (H-len(card))/2)
	out := make([]string, 0, H)
	for i := 0; i < top; i++ {
		out = append(out, "")
	}
	padL := strings.Repeat(" ", max(0, (W-bw)/2))
	for _, l := range card {
		out = append(out, padL+l)
	}
	return strings.Join(out, "\n")
}

// wrapText breaks a line at spaces so that no piece is wider than w cells
func wrapText(s string, w int) []string {
	var out []string
	cur := ""
	for _, word := range strings.Fields(s) {
		if cur != "" && lipgloss.Width(cur)+1+lipgloss.Width(word) > w {
			out = append(out, cur)
			cur = word
		} else if cur == "" {
			cur = word
		} else {
			cur += " " + word
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func init() {
	for k, v := range map[string][3]string{
		"s.swOn":          {"вкл", "увімк", "on"},
		"s.hEq":           {"ЗВУК", "ЗВУК", "SOUND"},
		"s.mpd":           {"Сервер mpd (mpc, ncmpcpp…)", "Сервер mpd (mpc, ncmpcpp…)", "mpd server (mpc, ncmpcpp…)"},
		"s.mpdOn":         {"вкл · %s", "увімк · %s", "on · %s"},
		"mpdOn":           {"mpd-клиенты могут подключаться к %s", "mpd-клієнти можуть під'єднуватися до %s", "mpd clients can connect to %s"},
		"mpdOff":          {"сервер mpd выключен", "сервер mpd вимкнено", "mpd server off"},
		"mpdFail":         {"порт %d занят (уже работает mpd?): %s", "порт %d зайнятий (вже працює mpd?): %s", "port %d is busy (is mpd running?): %s"},
		"s.norm":          {"Выравнивание громкости", "Вирівнювання гучності", "Even loudness"},
		"s.normOn":        {"вкл: треки одинаково громкие", "увімк: треки однаково гучні", "on: every track equally loud"},
		"s.eqOn":          {"Эквалайзер звука", "Еквалайзер звуку", "Sound equalizer"},
		"s.eqPreset":      {"Пресет", "Пресет", "Preset"},
		"s.eqp.flat":      {"ровно", "рівно", "flat"},
		"s.eqp.bass":      {"бас", "бас", "bass"},
		"s.eqp.vocal":     {"вокал", "вокал", "vocal"},
		"s.eqp.treble":    {"верха", "верхи", "treble"},
		"s.eqp.rock":      {"рок", "рок", "rock"},
		"s.eqp.custom":    {"свой", "свій", "custom"},
		"s.hintPick":      {"←↑↓→ или мышь — выбрать · Enter — применить · # — ввести #RRGGBB · Esc", "←↑↓→ або миша — вибрати · Enter — застосувати · # — ввести #RRGGBB · Esc", "←↑↓→ or the mouse — pick · Enter — apply · # — type #RRGGBB · Esc"},
		"s.pickWas":       {"было", "було", "was"},
		"s.act.newsClear": {"Очистить историю обновлений", "Очистити історію оновлень", "Clear the update history"},
		"news.empty":      {"История пуста — она появится со следующим обновлением.", "Історія порожня — вона з'явиться з наступним оновленням.", "The history is empty — it will come back with the next update."},
		"news.cleared":    {"История обновлений очищена", "Історію оновлень очищено", "Update history cleared"},
		"s.act.news":      {"История обновлений", "Історія оновлень", "Update history"},
		"news.title":      {"ЧТО НОВОГО", "ЩО НОВОГО", "WHAT'S NEW"},
		"news.history":    {"ИСТОРИЯ ОБНОВЛЕНИЙ", "ІСТОРІЯ ОНОВЛЕНЬ", "UPDATE HISTORY"},
		"news.close":      {"Любая клавиша — закрыть", "Будь-яка клавіша — закрити", "Any key closes"},
		"news.more":       {"… и ещё %d — полный список в README", "… і ще %d — повний список у README", "… and %d more: the whole list is in the README"},
	} {
		tr[k] = v
	}
}
