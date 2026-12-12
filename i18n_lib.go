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
	"subSaved":   {"сервер на связи: ищи в поиске с источником SUB (Tab). «*» — случайные песни", "сервер на зв'язку: шукай у пошуку з джерелом SUB (Tab). «*» — випадкові пісні", "the server answers: search with the SUB source (Tab). “*” brings random songs"},
}
