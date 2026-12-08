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
	"s.shortcutDone": {"ярлык BlankCloud создан на рабочем столе", "ярлик BlankCloud створено на робочому столі", "BlankCloud shortcut created on the desktop"},
	"s.shortcutErr":  {"не удалось создать ярлык", "не вдалося створити ярлик", "could not create the shortcut"},
	"s.animOnStyle":  {"вкл (в стиле интерфейса)", "увімк (у стилі інтерфейсу)", "on (in the interface style)"},
}
