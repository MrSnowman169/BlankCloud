package main

// strings of the settings screen (Z) and action names: ru, uk, en
func init() {
	for k, v := range trSettings {
		tr[k] = v
	}
}

var trSettings = map[string][3]string{
	// ---- action names (settings screen + help)
	"a.play":     {"пауза / играть", "пауза / грати", "pause / play"},
	"a.next":     {"следующий трек", "наступний трек", "next track"},
	"a.prev":     {"предыдущий трек", "попередній трек", "previous track"},
	"a.seekFwd":  {"вперёд на 5 с", "вперед на 5 с", "seek +5 s"},
	"a.seekBack": {"назад на 5 с", "назад на 5 с", "seek −5 s"},
	"a.volUp":    {"громче", "гучніше", "volume up"},
	"a.volDown":  {"тише", "тихіше", "volume down"},
	"a.wave":     {"волна", "хвиля", "wave"},
	"a.shuffle":  {"перемешать", "перемішати", "shuffle"},
	"a.repeat":   {"повтор", "повтор", "repeat"},
	"a.search":   {"поиск", "пошук", "search"},
	"a.import":   {"импорт по ссылке", "імпорт за посиланням", "import by link"},
	"a.newPl":    {"новый плейлист", "новий плейлист", "new playlist"},
	"a.like":     {"♥ в Liked", "♥ у Liked", "♥ to Liked"},
	"a.add":      {"добавить в плейлист", "додати до плейлиста", "add to playlist"},
	"a.delete":   {"удалить", "видалити", "delete"},
	"a.art":      {"обложка ASCII ↔ пиксели", "обкладинка ASCII ↔ пікселі", "cover ASCII ↔ pixels"},
	"a.theme":    {"следующая тема", "наступна тема", "next theme"},
	"a.lang":     {"язык", "мова", "language"},
	"a.settings": {"настройки", "налаштування", "settings"},
	"a.help":     {"справка", "довідка", "help"},
	"a.focus":    {"плейлисты ↔ треки", "плейлисти ↔ треки", "playlists ↔ tracks"},
	"a.quit":     {"выход", "вихід", "quit"},

	// ---- settings screen
	"s.hTheme":    {"ТЕМА", "ТЕМА", "THEME"},
	"s.hLang":     {"ЯЗЫК", "МОВА", "LANGUAGE"},
	"s.hKeys":     {"КЛАВИШИ", "КЛАВІШІ", "KEYS"},
	"s.theme":     {"Тема", "Тема", "Theme"},
	"s.custom":    {"Своя тема (custom)", "Своя тема (custom)", "Custom theme"},
	"s.auto":      {"авто: из одного цвета", "авто: з одного кольору", "auto: from one color"},
	"s.manual":    {"вручную: все цвета", "вручну: усі кольори", "manual: every color"},
	"s.lang":      {"Язык", "Мова", "Language"},
	"s.reset":     {"Сбросить клавиши", "Скинути клавіші", "Reset keys"},
	"s.c.accent":  {"Акцентный цвет", "Акцентний колір", "Accent color"},
	"s.c.a":       {"Акцент", "Акцент", "Accent"},
	"s.c.b":       {"Второй акцент", "Другий акцент", "Second accent"},
	"s.c.c":       {"Глубокий акцент", "Глибокий акцент", "Deep accent"},
	"s.c.text":    {"Текст", "Текст", "Text"},
	"s.c.dim":     {"Приглушённый текст", "Приглушений текст", "Dim text"},
	"s.c.deep":    {"Фон кнопок / рамки", "Тло кнопок / рамки", "Buttons / frames"},
	"s.c.play":    {"Играет / вкл.", "Грає / увімк.", "Playing / on"},
	"s.c.back":    {"Обратная сторона обложки", "Зворотний бік обкладинки", "Cover back side"},
	"s.pressKey":  {"нажми новую клавишу… (Esc — отмена)", "натисни нову клавішу… (Esc — скасувати)", "press a new key… (Esc to cancel)"},
	"s.hint":      {"↑↓ выбор · ←→ изменить · Enter — править · Esc / Z — закрыть", "↑↓ вибір · ←→ змінити · Enter — редагувати · Esc / Z — закрити", "↑↓ select · ←→ change · Enter edit · Esc / Z close"},
	"s.hintKey":   {"Нажми клавишу для этого действия. Esc — отмена", "Натисни клавішу для цієї дії. Esc — скасувати", "Press the key for this action. Esc cancels"},
	"s.hintHex":   {"Цвет в формате #RRGGBB, например #FF8FB1. Enter — применить, Esc — отмена", "Колір у форматі #RRGGBB, наприклад #FF8FB1. Enter — застосувати, Esc — скасувати", "Color as #RRGGBB, e.g. #FF8FB1. Enter applies, Esc cancels"},
	"s.applied":   {"цвет применён, тема custom", "колір застосовано, тема custom", "color applied, theme custom"},
	"s.badHex":    {"нужен цвет вида #RRGGBB", "потрібен колір виду #RRGGBB", "need a color like #RRGGBB"},
	"s.bound":     {"«%s» → %s", "«%s» → %s", "“%s” → %s"},
	"s.swapped":   {"«%s» теперь на %s", "«%s» тепер на %s", "“%s” moved to %s"},
	"s.keyFixed":  {"эту клавишу занять нельзя (стрелки ↑↓, Enter, Esc, Ctrl+C)", "цю клавішу зайняти не можна (стрілки ↑↓, Enter, Esc, Ctrl+C)", "this key is reserved (↑↓, Enter, Esc, Ctrl+C)"},
	"s.resetDone": {"клавиши сброшены по умолчанию", "клавіші скинуто до типових", "keys reset to defaults"},

	// ---- v0.4: player / search
	"s.hPlayer":  {"ПЛЕЕР И ПОИСК", "ПЛЕЄР І ПОШУК", "PLAYER & SEARCH"},
	"s.speed":    {"Скорость вращения обложки", "Швидкість обертання обкладинки", "Cover spin speed"},
	"s.junk":     {"Убирать мусор из поиска", "Прибирати сміття з пошуку", "Hide junk in search"},
	"s.on":       {"да: превью, караоке, дубли", "так: превʼю, караоке, дублі", "yes: previews, karaoke, dupes"},
	"s.off":      {"нет, показывать всё", "ні, показувати все", "no, show everything"},
	"kindArtist": {"артист", "артист", "artist"},
	"kindAlbum":  {"альбом", "альбом", "album"},
	"spNeedKey":  {"для поиска по Spotify нужен Client ID: bcd --setup", "для пошуку Spotify потрібен Client ID: bcd --setup", "Spotify search needs a Client ID: bcd --setup"},

	"h.rebind": {"  клавиши и цвета меняются в настройках: Z", "  клавіші й кольори змінюються в налаштуваннях: Z", "  change keys and colors in settings: Z"},
}
