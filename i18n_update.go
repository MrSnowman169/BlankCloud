package main

// strings of the automatic update (update.go) and of the uninstall prompt: ru, uk, en
func init() {
	for k, v := range trUpdate {
		tr[k] = v
	}
}

var trUpdate = map[string][3]string{
	"updating":       {"доступна новая версия %s — загружаю…", "доступна нова версія %s — завантажую…", "new version %s available — downloading…"},
	"updated":        {"обновлено до %s — перезапусти BlankCloud, чтобы применить", "оновлено до %s — перезапусти BlankCloud, щоб застосувати", "updated to %s — restart BlankCloud to apply it"},
	"updateFail":     {"обновление не удалось: %v", "оновлення не вдалося: %v", "update failed: %v"},
	"updateChecking": {"проверяю обновления…", "перевіряю оновлення…", "checking for updates…"},
	"updateNo":       {"уже последняя версия (%s)", "вже остання версія (%s)", "already the latest version (%s)"},
	"updateDev":      {"это сборка для разработки — обновления не проверяются", "це збірка для розробки — оновлення не перевіряються", "this is a development build — updates are not checked"},
	"uninstalledAll": {"Команды blankcloud / bcd удалены, а плейлисты, настройки и API-ключи — тоже.", "Команди blankcloud / bcd видалено, а плейлисти, налаштування й API-ключі — теж.", "blankcloud / bcd commands removed, and so are playlists, settings and API keys."},
	"purgeAsk":       {"Удалить также плейлисты, настройки и API-ключи? [y/N]", "Видалити також плейлисти, налаштування та API-ключі? [y/N]", "Also delete playlists, settings and API keys? [y/N]"},
}
