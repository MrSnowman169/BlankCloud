package main

import "fmt"

// UI language: 0 = ru, 1 = uk, 2 = en
var lang = 0

var langCodes = []string{"ru", "uk", "en"}
var langNames = []string{"Русский", "Українська", "English"}

func setLang(code string) {
	lang = 0
	for i, c := range langCodes {
		if c == code {
			lang = i
		}
	}
}

func T(key string) string {
	if s, ok := tr[key]; ok {
		return s[lang]
	}
	return key
}

func Tf(key string, a ...any) string { return fmt.Sprintf(T(key), a...) }

var tr = map[string][3]string{
	// ---- player / statuses
	"mpvMissing":   {"mpv не найден — воспроизведение недоступно", "mpv не знайдено — відтворення недоступне", "mpv not found — playback unavailable"},
	"mpvNoConn":    {"нет связи с mpv: %v", "немає зв'язку з mpv: %v", "can't connect to mpv: %v"},
	"queueEnd":     {"очередь закончилась", "черга закінчилась", "queue finished"},
	"playFail":     {"не удалось воспроизвести: %s", "не вдалося відтворити: %s", "can't play: %s"},
	"searchErr":    {"поиск: %s", "пошук: %s", "search: %s"},
	"found":        {"найдено %d", "знайдено %d", "found %d"},
	"importErr":    {"импорт: %s", "імпорт: %s", "import: %s"},
	"imported":     {"импортировано «%s»: %d треков", "імпортовано «%s»: %d треків", "imported “%s”: %d tracks"},
	"theme":        {"тема: %s", "тема: %s", "theme: %s"},
	"langSet":      {"язык: русский", "мова: українська", "language: English"},
	"alreadyIn":    {"уже есть в «%s»", "вже є в «%s»", "already in “%s”"},
	"addedTo":      {"добавлено в «%s»", "додано до «%s»", "added to “%s”"},
	"delTrack":     {"удалить трек «%s»?", "видалити трек «%s»?", "delete track “%s”?"},
	"delPl":        {"удалить плейлист «%s»?", "видалити плейлист «%s»?", "delete playlist “%s”?"},
	"cantDelLiked": {"Liked удалить нельзя", "Liked видалити не можна", "Liked can't be deleted"},
	"searching":    {"ищу «%s»…", "шукаю «%s»…", "searching “%s”…"},
	"importing":    {"импорт…", "імпорт…", "importing…"},
	"created":      {"создан плейлист «%s»", "створено плейлист «%s»", "playlist “%s” created"},
	"tooSmall":     {" :: окно слишком маленькое (нужно ≥ 60×16)", " :: вікно замале (потрібно ≥ 60×16)", " :: window too small (need ≥ 60×16)"},
	"silence":      {"— тишина —", "— тиша —", "— silence —"},
	"hintSearch":   {"нажми / или кнопку SEARCH внизу", "натисни / або кнопку SEARCH внизу", "press / or the SEARCH button below"},
	"addToHint":    {" добавить в плейлист: клик / ↑↓ Enter · Esc", " додати до плейлиста: клік / ↑↓ Enter · Esc", " add to playlist: click / ↑↓ Enter · Esc"},
	"empty1":       {"  пусто.", "  порожньо.", "  empty."},
	"empty2":       {"  / — поиск,  a / ПКМ — добавить трек сюда,", "  / — пошук,  a / ПКМ — додати трек сюди,", "  / — search,  a / right click — add a track here,"},
	"empty3":       {"  i — импорт плейлиста или канала по ссылке", "  i — імпорт плейлиста або каналу за посиланням", "  i — import a playlist or channel by link"},
	"fSearch":      {"ПОИСК", "ПОШУК", "SEARCH"},
	"fSearchHint":  {"   Tab источник · Enter · Esc", "   Tab джерело · Enter · Esc", "   Tab source · Enter · Esc"},
	"fImport":      {"ИМПОРТ", "ІМПОРТ", "IMPORT"},
	"fImportHint":  {"   ссылка Spotify / YouTube / YT Music / SoundCloud, канал или «liked»", "   посилання Spotify / YouTube / YT Music / SoundCloud, канал або «liked»", "   Spotify / YouTube / YT Music / SoundCloud link, channel or “liked”"},
	"fNewPl":       {"НОВЫЙ ПЛЕЙЛИСТ", "НОВИЙ ПЛЕЙЛИСТ", "NEW PLAYLIST"},
	"yes":          {"ДА", "ТАК", "YES"},
	"no":           {"НЕТ", "НІ", "NO"},

	// ---- wave
	"waveStart":   {"волна от «%s»…", "хвиля від «%s»…", "wave from “%s”…"},
	"wavePl":      {"волна по плейлисту «%s»…", "хвиля за плейлистом «%s»…", "wave from playlist “%s”…"},
	"waveOff":     {"волна выключена", "хвилю вимкнено", "wave off"},
	"waveOn":      {"волна: %d треков впереди", "хвиля: %d треків попереду", "wave: %d tracks ahead"},
	"waveFail":    {"волна: не нашёл похожих (%s)", "хвиля: не знайшов схожих (%s)", "wave: no similar tracks (%s)"},
	"waveNothing": {"включи трек или выбери плейлист, потом W", "увімкни трек або обери плейлист, потім W", "play a track or pick a playlist, then W"},

	// ---- help
	"h.mouse1": {"клик — выбрать, двойной клик — играть", "клік — обрати, подвійний клік — грати", "click — select, double click — play"},
	"h.mouse2": {"ПКМ по треку — добавить в плейлист", "ПКМ по треку — додати до плейлиста", "right click a track — add to playlist"},
	"h.mouse3": {"колесо над плеером — громкость", "коліщатко над плеєром — гучність", "wheel over the player — volume"},
	"h.mouse4": {"клик по полосе — перемотка, по обложке — стиль", "клік по смузі — перемотка, по обкладинці — стиль", "click the bar — seek, the cover — style"},
	"h.mouse":  {"мышь", "миша", "mouse"},
	"h.nav":    {"навигация", "навігація", "navigate"},
	"h.tab":    {"плейлисты ↔ треки", "плейлисти ↔ треки", "playlists ↔ tracks"},
	"h.enter":  {"открыть / играть", "відкрити / грати", "open / play"},
	"h.space":  {"пауза / играть", "пауза / грати", "pause / play"},
	"h.np":     {"следующий / предыдущий", "наступний / попередній", "next / previous"},
	"h.seek":   {"перемотка ±5с", "перемотка ±5с", "seek ±5s"},
	"h.vol":    {"громкость", "гучність", "volume"},
	"h.sr":     {"shuffle / repeat", "shuffle / repeat", "shuffle / repeat"},
	"h.wave":   {"ВОЛНА: похожие треки без конца", "ХВИЛЯ: схожі треки без кінця", "WAVE: endless similar tracks"},
	"h.search": {"поиск (Tab: YouTube ↔ SoundCloud)", "пошук (Tab: YouTube ↔ SoundCloud)", "search (Tab: YouTube ↔ SoundCloud)"},
	"h.import": {"импорт плейлиста или канала", "імпорт плейлиста або каналу", "import a playlist or channel"},
	"h.new":    {"создать плейлист", "створити плейлист", "new playlist"},
	"h.add":    {"добавить трек в плейлист", "додати трек до плейлиста", "add track to playlist"},
	"h.like":   {"♥ в Liked (в волне — больше похожих)", "♥ у Liked (у хвилі — більше схожих)", "♥ to Liked (in wave — more like this)"},
	"h.del":    {"удалить трек / плейлист", "видалити трек / плейлист", "delete track / playlist"},
	"h.art":    {"обложка: ASCII ↔ пиксели", "обкладинка: ASCII ↔ пікселі", "cover: ASCII ↔ pixels"},
	"h.theme":  {"сменить тему", "змінити тему", "change theme"},
	"h.lang":   {"язык: RU / UK / EN", "мова: RU / UK / EN", "language: RU / UK / EN"},
	"h.quit":   {"выход", "вихід", "quit"},
	"h.keys":   {"  ключи API: blankcloud --setup", "  ключі API: blankcloud --setup", "  API keys: blankcloud --setup"},
	"h.close":  {"  любая клавиша или клик — закрыть", "  будь-яка клавіша або клік — закрити", "  any key or click — close"},

	// ---- sources
	"noYtdlp":     {"yt-dlp не установлен", "yt-dlp не встановлено", "yt-dlp is not installed"},
	"badLink":     {"не понял ссылку: нужен Spotify / YouTube / YT Music / SoundCloud", "не зрозумів посилання: потрібен Spotify / YouTube / YT Music / SoundCloud", "unknown link: need Spotify / YouTube / YT Music / SoundCloud"},
	"notPlaylist": {"это не плейлист и не канал (нужен list=… или /@артист)", "це не плейлист і не канал (потрібен list=… або /@артист)", "not a playlist or channel (need list=… or /@artist)"},
	"emptyPl":     {"плейлист пуст или приватный", "плейлист порожній або приватний", "playlist is empty or private"},
	"ytdlpReads":  {"yt-dlp читает плейлист…", "yt-dlp читає плейлист…", "yt-dlp is reading the playlist…"},
	"loadedN":     {"загружено %d треков…", "завантажено %d треків…", "loaded %d tracks…"},
	"spNoID":      {"не нашёл id плейлиста/альбома в ссылке Spotify", "не знайшов id плейлиста/альбому в посиланні Spotify", "no playlist/album id in the Spotify link"},
	"spLikedKey":  {"для Liked Songs нужен Spotify Client ID (blankcloud --setup)", "для Liked Songs потрібен Spotify Client ID (blankcloud --setup)", "Liked Songs need a Spotify Client ID (blankcloud --setup)"},
	"spEmbed":     {"читаю публичную страницу Spotify…", "читаю публічну сторінку Spotify…", "reading the public Spotify page…"},
	"spBrowser":   {"открываю браузер для входа в Spotify… (2 мин)", "відкриваю браузер для входу в Spotify… (2 хв)", "opening the browser for Spotify login… (2 min)"},
	"spTimeout":   {"вход в Spotify не завершён (таймаут)", "вхід у Spotify не завершено (таймаут)", "Spotify login timed out"},
	"spDenied":    {"авторизация отклонена: %s", "авторизацію відхилено: %s", "authorization denied: %s"},
	"spOK":        {"BlankCloud подключён к Spotify — можно закрыть вкладку", "BlankCloud під'єднано до Spotify — можна закрити вкладку", "BlankCloud is connected to Spotify — you can close this tab"},
	"spN":         {"Spotify: %d треков…", "Spotify: %d треків…", "Spotify: %d tracks…"},

	// ---- deps / install
	"depMissing":  {" [!] не найден %s\n     установи: %s", " [!] не знайдено %s\n     встанови: %s", " [!] %s not found\n     install: %s"},
	"ytdlpOld":    {"     (версия из apt часто устаревшая — YouTube с ней не играет; обновление: sudo yt-dlp -U)", "     (версія з apt часто застаріла — YouTube з нею не грає; оновлення: sudo yt-dlp -U)", "     (the apt version is often outdated and YouTube won't play; update: sudo yt-dlp -U)"},
	"installed":   {"Готово! Теперь в любом терминале можно писать:  blankcloud  или  bcd", "Готово! Тепер у будь-якому терміналі можна писати:  blankcloud  або  bcd", "Done! Now type  blankcloud  or  bcd  in any terminal"},
	"installedW":  {"А ещё работает Win+R → blankcloud / bcd. Новые окна терминала увидят команду сразу, уже открытые — после перезапуска.", "А ще працює Win+R → blankcloud / bcd. Нові вікна термінала побачать команду одразу, вже відкриті — після перезапуску.", "Win+R → blankcloud / bcd works too. New terminal windows see the command right away, already open ones after a restart."},
	"installPath": {"Добавь в ~/.bashrc или ~/.zshrc:  export PATH=\"$HOME/.local/bin:$PATH\"", "Додай у ~/.bashrc або ~/.zshrc:  export PATH=\"$HOME/.local/bin:$PATH\"", "Add to ~/.bashrc or ~/.zshrc:  export PATH=\"$HOME/.local/bin:$PATH\""},
	"uninstalled": {"Команды blankcloud / bcd удалены (настройки и плейлисты сохранены).", "Команди blankcloud / bcd видалено (налаштування і плейлисти збережено).", "blankcloud / bcd commands removed (settings and playlists kept)."},
	"installFail": {"не удалось установить: %v", "не вдалося встановити: %v", "install failed: %v"},
	"askInstall":  {"Сделать команды  blankcloud  и  bcd  для запуска из терминала%s? [Y/n]", "Зробити команди  blankcloud  і  bcd  для запуску з термінала%s? [Y/n]", "Create  blankcloud  and  bcd  commands to start from a terminal%s? [Y/n]"},
	"andWinR":     {" и Win+R", " і Win+R", " and Win+R"},

	// ---- wizard
	"w.first":   {" ПЕРВЫЙ ЗАПУСК // НАСТРОЙКА", " ПЕРШИЙ ЗАПУСК // НАЛАШТУВАННЯ", " FIRST RUN // SETUP"},
	"w.free":    {" Все ключи бесплатные. Любой шаг можно пропустить (просто Enter).", " Усі ключі безкоштовні. Будь-який крок можна пропустити (просто Enter).", " All keys are free. Any step can be skipped (just press Enter)."},
	"w.where":   {" Ключи хранятся только у тебя: %s", " Ключі зберігаються тільки в тебе: %s", " Keys are stored only on your machine: %s"},
	"w.again":   {" Повторить настройку: blankcloud --setup", " Повторити налаштування: blankcloud --setup", " Run setup again: blankcloud --setup"},
	"w.ytTitle": {"  (необязательно: ускоряет поиск и импорт)", "  (необов'язково: прискорює пошук та імпорт)", "  (optional: faster search and import)"},
	"w.yt": {`   1. Открой https://console.cloud.google.com/ и войди в Google-аккаунт
   2. Сверху "Select project" -> "New project" -> любое имя -> Create
   3. Меню -> "APIs & Services" -> "Library" -> найди "YouTube Data API v3" -> Enable
   4. "APIs & Services" -> "Credentials" -> "+ Create credentials" -> "API key"
   5. Скопируй ключ (начинается с AIza...) и вставь ниже`,
		`   1. Відкрий https://console.cloud.google.com/ і увійди в Google-акаунт
   2. Зверху "Select project" -> "New project" -> будь-яка назва -> Create
   3. Меню -> "APIs & Services" -> "Library" -> знайди "YouTube Data API v3" -> Enable
   4. "APIs & Services" -> "Credentials" -> "+ Create credentials" -> "API key"
   5. Скопіюй ключ (починається з AIza...) і встав нижче`,
		`   1. Open https://console.cloud.google.com/ and sign in with Google
   2. At the top "Select project" -> "New project" -> any name -> Create
   3. Menu -> "APIs & Services" -> "Library" -> find "YouTube Data API v3" -> Enable
   4. "APIs & Services" -> "Credentials" -> "+ Create credentials" -> "API key"
   5. Copy the key (starts with AIza...) and paste it below`},
	"w.ytNo":    {"   Без ключа поиск и импорт идут через yt-dlp — тоже работает, чуть медленнее.", "   Без ключа пошук та імпорт ідуть через yt-dlp — теж працює, трохи повільніше.", "   Without a key search and import use yt-dlp — works too, a bit slower."},
	"w.spTitle": {"  (для импорта своих плейлистов и Liked)", "  (для імпорту своїх плейлистів і Liked)", "  (to import your own playlists and Liked)"},
	"w.sp": {`   1. Открой https://developer.spotify.com/dashboard и войди
   2. "Create app": имя и описание любые
      Redirect URI вставь РОВНО:  %s
      В "Which API/SDKs" отметь "Web API" -> Save
   3. Открой приложение -> "Settings" -> скопируй "Client ID"`,
		`   1. Відкрий https://developer.spotify.com/dashboard і увійди
   2. "Create app": назва та опис будь-які
      Redirect URI встав ТОЧНО:  %s
      У "Which API/SDKs" познач "Web API" -> Save
   3. Відкрий застосунок -> "Settings" -> скопіюй "Client ID"`,
		`   1. Open https://developer.spotify.com/dashboard and sign in
   2. "Create app": any name and description
      Redirect URI must be EXACTLY:  %s
      In "Which API/SDKs" tick "Web API" -> Save
   3. Open the app -> "Settings" -> copy "Client ID"`},
	"w.spNo": {`   Секрет НЕ нужен. Чужие публичные плейлисты импортируются и без ключа.
   Spotify не даёт стримить музыку, поэтому треки сами находятся на YouTube.`,
		`   Секрет НЕ потрібен. Чужі публічні плейлисти імпортуються і без ключа.
   Spotify не дає стримити музику, тому треки самі знаходяться на YouTube.`,
		`   No secret needed. Other people's public playlists import without a key.
   Spotify doesn't allow streaming, so tracks are found and played from YouTube.`},
	"w.scTitle": {"  (необязательно)", "  (необов'язково)", "  (optional)"},
	"w.sc": {`   Официальный ключ SoundCloud теперь выдают только с платной подпиской Artist Pro,
   но он не нужен: поиск и импорт SoundCloud работают через yt-dlp БЕЗ ключа. Есть client_id — вставь.`,
		`   Офіційний ключ SoundCloud тепер видають лише з платною підпискою Artist Pro,
   але він не потрібен: пошук та імпорт SoundCloud працюють через yt-dlp БЕЗ ключа. Є client_id — встав.`,
		`   SoundCloud now issues API keys only with a paid Artist Pro subscription,
   but you don't need one: SoundCloud search and import work via yt-dlp WITHOUT a key. Have a client_id? Paste it.`},
	"w.saveErr": {" ошибка сохранения: %v", " помилка збереження: %v", " save error: %v"},
	"w.done":    {" ГОТОВО. Нажми Enter, чтобы войти…", " ГОТОВО. Натисни Enter, щоб увійти…", " DONE. Press Enter to start…"},
	"w.lang":    {" Выбери язык / Обери мову / Choose language", " Выбери язык / Обери мову / Choose language", " Выбери язык / Обери мову / Choose language"},

	"cliHelp": {" — консольный музыкальный плеер\n  --setup      заново ввести API-ключи и язык\n  --install    команды blankcloud / bcd в терминале\n  --uninstall  убрать эти команды\n  --version    версия",
		" — консольний музичний плеєр\n  --setup      заново ввести API-ключі та мову\n  --install    команди blankcloud / bcd у терміналі\n  --uninstall  прибрати ці команди\n  --version    версія",
		" — terminal music player\n  --setup      enter API keys and language again\n  --install    blankcloud / bcd terminal commands\n  --uninstall  remove those commands\n  --version    version"},
	"runErr": {"ошибка: %v", "помилка: %v", "error: %v"},
}
