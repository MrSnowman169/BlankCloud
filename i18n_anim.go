package main

// strings of the greeting / farewell animations: ru, uk, en
func init() {
	for k, v := range trAnim {
		tr[k] = v
	}
}

var trAnim = map[string][3]string{
	"an.morning": {"доброе утро", "доброго ранку", "good morning"},
	"an.day":     {"добрый день", "добрий день", "good afternoon"},
	"an.evening": {"добрый вечер", "добрий вечір", "good evening"},
	"an.night":   {"доброй ночи", "доброї ночі", "good night"},
	"an.sub":     {"включай музыку ♪", "вмикай музику ♪", "let the music play ♪"},
	"an.bye":     {"до встречи", "до зустрічі", "see you soon"},
	"an.byeSub":  {"музыка подождёт тебя ♪", "музика зачекає на тебе ♪", "the music will wait for you ♪"},
}
