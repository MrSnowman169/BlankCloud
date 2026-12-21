package main

// strings of the downloads (downloads.go, download_queue.go): ru, uk, en
func init() {
	for k, v := range map[string][3]string{
		"a.download":       {"скачать (меню)", "завантажити (меню)", "download (menu)"},
		"a.downloadTrack":  {"скачать трек сразу", "завантажити трек одразу", "download the track at once"},
		"dl.button":        {"скачать", "завантажити", "download"},
		"dl.track":         {"Трек", "Трек", "Track"},
		"dl.playlist":      {"Плейлист", "Плейлист", "Playlist"},
		"dl.folder":        {"Папка", "Тека", "Folder"},
		"dl.queueButton":   {"Очередь", "Черга", "Queue"},
		"dl.queue":         {"Очередь загрузок", "Черга завантажень", "Download queue"},
		"dl.queueClose":    {"Esc · Назад", "Esc · Назад", "Esc · Back"},
		"dl.emptyQueue":    {"Очередь пуста", "Черга порожня", "The queue is empty"},
		"dl.select":        {"Выбери трек или плейлист с треками", "Вибери трек або плейлист із треками", "Select a track or a playlist with tracks"},
		"dl.waiting":       {"В очереди", "У черзі", "Queued"},
		"dl.active":        {"Скачивается", "Завантажується", "Downloading"},
		"dl.saved":         {"Скачан", "Завантажено", "Downloaded"},
		"dl.cached":        {"Уже скачан", "Уже є", "Already saved"},
		"dl.failed":        {"Ошибка", "Помилка", "Failed"},
		"dl.waitingCount":  {"в очереди %d", "у черзі %d", "%d queued"},
		"dl.loadingList":   {"Загружаю список треков…", "Завантажую список треків…", "Loading the track list…"},
		"dl.listSaved":     {"Плейлист «%s» скачан", "Плейлист «%s» завантажено", "Playlist “%s” downloaded"},
		"dl.listFailed":    {"Плейлист «%s» не сохранён: %s", "Плейлист «%s» не збережено: %s", "Could not save playlist “%s”: %s"},
		"dl.noSegment":     {"трек из CUE-образа не скачать отдельно", "трек із CUE-образу не завантажити окремо", "a track of a CUE image cannot be downloaded on its own"},
		"dl.badFormat":     {"этот формат аудио не скачивается", "цей формат аудіо не завантажується", "this audio format cannot be downloaded"},
		"dl.badURL":        {"этот адрес не скачивается", "ця адреса не завантажується", "this address cannot be downloaded"},
		"dl.open":          {"Мои загрузки", "Мої завантаження", "My downloads"},
		"dl.empty":         {"Сначала скачай треки на ПК", "Спочатку завантаж треки на ПК", "Download tracks on the PC first"},
		"a.sendDownloads":  {"передать загрузки на телефон", "передати завантаження на телефон", "send the downloads to the phone"},
		"dl.phone":         {"на телефон", "на телефон", "to phone"},
		"dl.queued":        {"Открой BlankCloud на телефоне: загрузки передадутся сами", "Відкрий BlankCloud на телефоні: завантаження передадуться самі", "Open BlankCloud on the phone: the downloads go over by themselves"},
		"dl.afterDownload": {"Передам файлы на телефон, когда всё скачается", "Передам файли на телефон, коли все завантажиться", "The files go to the phone once everything is downloaded"},
		"dl.noFile":        {"yt-dlp не отдал аудиофайл", "yt-dlp не віддав аудіофайл", "yt-dlp produced no audio file"},
	} {
		tr[k] = v
	}
}
