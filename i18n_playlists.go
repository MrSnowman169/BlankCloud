package main

// strings for saving opened lists and renaming playlists: ru, uk, en
func init() {
	for k, v := range trPlaylists {
		tr[k] = v
	}
}

var trPlaylists = map[string][3]string{
	"plSaved":         {"сохранено как плейлист «%s» · треков: %d", "збережено як плейлист «%s» · треків: %d", "saved as playlist “%s” · %d tracks"},
	"plExists":        {"плейлист «%s» уже есть", "плейлист «%s» вже є", "playlist “%s” already exists"},
	"plNothing":       {"в этом списке нет треков для сохранения", "у цьому списку немає треків для збереження", "no tracks to save in this list"},
	"plNoRenameLiked": {"Liked переименовать нельзя", "Liked перейменувати не можна", "Liked can't be renamed"},
	"plRenamed":       {"«%s» → «%s»", "«%s» → «%s»", "“%s” → “%s”"},
	"fRename":         {"ПЕРЕИМЕНОВАТЬ", "ПЕРЕЙМЕНУВАТИ", "RENAME"},
	"fRenameHint":     {"   Enter — сохранить · Esc — отмена", "   Enter — зберегти · Esc — скасувати", "   Enter saves · Esc cancels"},
	"h.mouse6":        {"2× ПКМ по своему плейлисту — переименовать", "2× ПКМ по своєму плейлисту — перейменувати", "2× right click your playlist — rename"},
	"h.saveList":      {"дважды на открытом альбоме / плейлисте — сохранить себе", "двічі на відкритому альбомі / плейлисті — зберегти собі", "twice on an opened album / playlist — save it to yours"},
}
