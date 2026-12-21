package main

import (
	"strings"
	"unicode"
)

// Rebindable actions. Arrow up/down, Enter, Esc and Ctrl+C are fixed.
type action struct{ id, def string }

var actions = []action{
	{"play", " "}, {"next", "n"}, {"prev", "p"}, {"seekFwd", "right"}, {"seekBack", "left"},
	{"volUp", "+"}, {"volDown", "-"}, {"wave", "w"}, {"shuffle", "s"}, {"shufflePl", "M"}, {"repeat", "r"},
	{"search", "/"}, {"import", "i"}, {"newPl", "c"}, {"like", "b"}, {"add", "a"}, // ♥ on B since 2.20 (F before)
	{"delete", "d"}, {"artist", "e"}, {"art", "x"}, {"theme", "t"}, {"lang", "l"}, {"settings", "z"},
	{"karaoke", "`"}, {"phone", "h"}, {"help", "?"}, {"focus", "tab"}, {"quit", "q"},
	{"download", "m"}, {"downloadTrack", "S"}, // the download menu · the selected track at once (Shift+S)
	{"sendDownloads", "u"}, // the downloads to the phone over Wi-Fi
}

// extra keys that work as long as the user didn't bind them to something else
// ("." and "," are where "/" and "?" sit on the Cyrillic layout)
var keyAliases = map[string]string{
	"=": "volUp", "_": "volDown", "ctrl+f": "search", ".": "search", ",": "help",
	"delete": "delete", "shift+tab": "focus",
}

var fixedKeys = map[string]bool{"up": true, "down": true, "enter": true, "esc": true, "ctrl+c": true,
	"pgup": true, "pgdown": true, "home": true, "end": true}

var (
	bindings = map[string]string{} // action → key
	keymap   = map[string]string{} // key → action
)

func loadKeys(custom map[string]string) {
	bindings = map[string]string{}
	for _, a := range actions {
		bindings[a.id] = a.def
		if k, ok := custom[a.id]; ok && k != "" && !fixedKeys[k] {
			bindings[a.id] = k
		}
	}
	// A key you gave to one action wins over the default of another: a new release that
	// brings a default you already use elsewhere leaves that action without a key
	// (bind it in Settings → Keys) instead of taking yours.
	for _, a := range actions {
		if custom[a.id] != "" {
			continue
		}
		for _, b := range actions {
			if b.id != a.id && custom[b.id] != "" && bindings[b.id] == bindings[a.id] {
				bindings[a.id] = ""
				break
			}
		}
		// … or it keeps the key it had before the default moved, when that one is free
		if old := formerDefaults[a.id]; bindings[a.id] == "" && old != "" && !keyIsTaken(old) {
			bindings[a.id] = old
		}
	}
	rebuildKeymap()
}

// formerDefaults: keys an action had by default before a release moved it (2.20: ♥ F → B,
// shuffle the playlist M → Shift+M, since M opens the downloads)
var formerDefaults = map[string]string{"like": "f", "shufflePl": "m"}

// keyIsTaken: some action has this key now
func keyIsTaken(k string) bool {
	for _, a := range actions {
		if bindings[a.id] == k {
			return true
		}
	}
	return false
}

func rebuildKeymap() {
	keymap = map[string]string{}
	for a, k := range keyAliases {
		keymap[a] = k
	}
	for _, a := range actions {
		if k := bindings[a.id]; k != "" {
			keymap[k] = a.id
		}
	}
}

// bind assigns key to an action; if another action had that key, the two swap.
// Returns the action that got the old key ("" when nothing was swapped).
func bind(act, key string) string {
	old := bindings[act]
	swapped := ""
	for _, a := range actions {
		if a.id != act && bindings[a.id] == key {
			bindings[a.id] = old
			swapped = a.id
		}
	}
	bindings[act] = key
	rebuildKeymap()
	return swapped
}

// customKeys returns only the bindings that differ from the defaults (what goes into config.json)
func customKeys() map[string]string {
	out := map[string]string{}
	for _, a := range actions {
		if bindings[a.id] != a.def {
			out[a.id] = bindings[a.id]
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ЙЦУКЕН → QWERTY by physical key position, so every binding also works on the
// Russian and Ukrainian layouts without switching
var cyrToLat = map[rune]rune{
	'й': 'q', 'ц': 'w', 'у': 'e', 'к': 'r', 'е': 't', 'н': 'y', 'г': 'u', 'ш': 'i', 'щ': 'o', 'з': 'p',
	'х': '[', 'ъ': ']', 'ї': ']', 'ф': 'a', 'ы': 's', 'і': 's', 'в': 'd', 'а': 'f', 'п': 'g', 'р': 'h',
	'о': 'j', 'л': 'k', 'д': 'l', 'ж': ';', 'э': '\'', 'є': '\'', 'я': 'z', 'ч': 'x', 'с': 'c', 'м': 'v',
	'и': 'b', 'т': 'n', 'ь': 'm', 'б': ',', 'ю': '.', 'ё': '`', 'ґ': '`',
}

func normKey(s string) string {
	r := []rune(s)
	if len(r) != 1 {
		return s
	}
	if l, ok := cyrToLat[unicode.ToLower(r[0])]; ok {
		if unicode.IsUpper(r[0]) {
			return string(unicode.ToUpper(l))
		}
		return string(l)
	}
	return s
}

// keyLabel shows a key the way people read it
func keyLabel(k string) string {
	if len(k) == 1 && k[0] >= 'A' && k[0] <= 'Z' { // a capital is the letter with Shift
		return "Shift+" + k
	}
	switch k {
	case "":
		return "—"
	case " ":
		return "Space"
	case "right":
		return "→"
	case "left":
		return "←"
	case "tab":
		return "Tab"
	case "shift+tab":
		return "Shift+Tab"
	case "backspace":
		return "Backspace"
	case "delete":
		return "Del"
	}
	if strings.HasPrefix(k, "ctrl+") || strings.HasPrefix(k, "alt+") || strings.HasPrefix(k, "f") && len(k) > 1 {
		return strings.ToUpper(k[:1]) + k[1:]
	}
	return k
}

// short label for the footer / buttons
func keyShort(act string) string {
	k := keyLabel(bindings[act])
	if k == "Space" {
		return "SPC"
	}
	return strings.ToUpper(k)
}
