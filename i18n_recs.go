package main

// strings of the recommendations (recs.go): ru, uk, en
func init() {
	for k, v := range map[string][3]string{
		"rec.forYou":   {"Для тебя", "Для тебе", "For you"},
		"rec.mayLike":  {"Может понравиться", "Може сподобатися", "You may like"},
		"rec.readOnly": {"рекомендации не редактируются: ♥ дважды сохранит копию", "рекомендації не редагуються: ♥ двічі збереже копію", "recommendations cannot be edited: ♥ twice saves a copy"},
		"s.recs":       {"Рекомендации внизу плейлистов", "Рекомендації внизу плейлистів", "Recommendations under the playlists"},
	} {
		tr[k] = v
	}
}
