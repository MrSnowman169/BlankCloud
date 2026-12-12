package main

// strings of the interface styles (settings → Style): ru, uk, en
func init() {
	for k, v := range trStyle {
		tr[k] = v
	}
}

var trStyle = map[string][3]string{
	"s.hStyle":       {"СТИЛЬ", "СТИЛЬ", "STYLE"},
	"s.style":        {"Стиль интерфейса", "Стиль інтерфейсу", "Interface style"},
	"s.hSystem":      {"СИСТЕМА", "СИСТЕМА", "SYSTEM"},
	"s.act.shortcut": {"Создать ярлык на рабочем столе", "Створити ярлик на робочому столі", "Create a desktop shortcut"},
	"s.act.assoc":    {"Открывать аудиофайлы через BlankCloud", "Відкривати аудіофайли через BlankCloud", "Open audio files with BlankCloud"},
	"s.assocDone":    {"готово: аудиофайлы открываются через BlankCloud", "готово: аудіофайли відкриваються через BlankCloud", "done: audio files now open with BlankCloud"},
	"s.assocWin":     {"готово: в «Открыть с помощью» выбери BlankCloud и отметь «Всегда»", "готово: у «Відкрити за допомогою» обери BlankCloud і познач «Завжди»", "done: pick BlankCloud in \"Open with\" and tick \"Always\""},
	"s.assocErr":     {"не удалось зарегистрировать", "не вдалося зареєструвати", "could not register"},
	"localFiles":     {"Файлы", "Файли", "Files"},
	"cueTrack":       {"Трек %d", "Трек %d", "Track %d"},
	"noAudio":        {"здесь нет аудиофайлов", "тут немає аудіофайлів", "no audio files here"},
	"pathMissing":    {"путь не найден: %s", "шлях не знайдено: %s", "path not found: %s"},
	"s.shortcutDone": {"ярлык BlankCloud создан на рабочем столе", "ярлик BlankCloud створено на робочому столі", "BlankCloud shortcut created on the desktop"},
	"s.shortcutErr":  {"не удалось создать ярлык", "не вдалося створити ярлик", "could not create the shortcut"},
	"s.animOnStyle":  {"вкл (в стиле интерфейса)", "увімк (у стилі інтерфейсу)", "on (in the interface style)"},
}
