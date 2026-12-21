package main

// strings of your own music: the LOC search (music folders), CUE sheets, the SUB search (Subsonic)
func init() {
	for k, v := range trLib {
		tr[k] = v
	}
}

var trLib = map[string][3]string{
	"noMusicDir": {"нет папки с музыкой: укажи её командой blankcloud --music-dir ~/Музыка",
		"немає теки з музикою: вкажи її командою blankcloud --music-dir ~/Музика",
		"no music folder: set one with blankcloud --music-dir ~/Music"},
	"musicDirSet":  {"папка с музыкой: %s (источник LOC в поиске)", "тека з музикою: %s (джерело LOC у пошуку)", "music folder: %s (the LOC search source)"},
	"musicDirAuto": {"папка с музыкой — системная: %s", "тека з музикою — системна: %s", "music folder: the system's one, %s"},
	"subBadAnswer": {"сервер ответил непонятно", "сервер відповів незрозуміло", "the server's answer makes no sense"},
	"subNotSet":    {"Subsonic не настроен: blankcloud --subsonic", "Subsonic не налаштовано: blankcloud --subsonic", "Subsonic is not set up: blankcloud --subsonic"},
	"subHelp": {"Свой сервер Subsonic, Navidrome, Airsonic, Gonic… Пароль не сохраняется, только токен. Пустой адрес выключает источник.",
		"Свій сервер Subsonic, Navidrome, Airsonic, Gonic… Пароль не зберігається, лише токен. Порожня адреса вимикає джерело.",
		"Your Subsonic, Navidrome, Airsonic, Gonic… server. The password is not kept, only a token. An empty address switches the source off."},
	"subAddr":    {"Адрес сервера (https://music.example.com)", "Адреса сервера (https://music.example.com)", "Server address (https://music.example.com)"},
	"subUser":    {"Пользователь", "Користувач", "User"},
	"subPass":    {"Пароль", "Пароль", "Password"},
	"subOff":     {"Subsonic выключен", "Subsonic вимкнено", "Subsonic switched off"},
	"subBadAddr": {"это не адрес сервера", "це не адреса сервера", "that is not a server address"},
	// browsing the server (2.20)
	"subBrowseHint": {"   Enter без текста — библиотека сервера · Tab источник · Esc", "   Enter без тексту — бібліотека сервера · Tab джерело · Esc", "   Enter with nothing typed — the server's library · Tab source · Esc"},
	"subLoading":    {"открываю библиотеку сервера…", "відкриваю бібліотеку сервера…", "opening the server's library…"},
	"subHome":       {"Библиотека сервера", "Бібліотека сервера", "Server library"},
	"subPlaylists":  {"Плейлисты", "Плейлисти", "Playlists"},
	"subAlbums":     {"Альбомы", "Альбоми", "Albums"},
	"subArtists":    {"Исполнители · %d", "Виконавці · %d", "Artists · %d"},
	"subNewest":     {"Недавно добавленные альбомы", "Нещодавно додані альбоми", "Recently added albums"},
	"subAllAlbums":  {"Все альбомы по алфавиту", "Усі альбоми за абеткою", "All albums, A to Z"},
	"subRandom":     {"Случайные песни", "Випадкові пісні", "Random songs"},
	"subSaved":      {"сервер на связи: ищи в поиске с источником SUB (Tab), Enter без текста — вся библиотека. «*» — случайные песни", "сервер на зв'язку: шукай у пошуку з джерелом SUB (Tab), Enter без тексту — уся бібліотека. «*» — випадкові пісні", "the server answers: search with the SUB source (Tab), Enter with nothing typed shows the whole library. “*” brings random songs"},
}
