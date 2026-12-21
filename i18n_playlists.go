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
	// editing with the mouse (2.20)
	"h.mouse7":   {"тащи трек — порядок, на плейлист — перенести · СКМ — удалить", "тягни трек — порядок, на плейлист — перенести · СКМ — видалити", "drag a track — reorder, onto a playlist — move · middle click — delete"},
	"dragOrder":  {"двигаю «%s» · отпусти, чтобы оставить здесь", "пересуваю «%s» · відпусти, щоб лишити тут", "moving “%s” · let go to leave it here"},
	"dragMoveTo": {"отпусти — перенести в «%s»", "відпусти — перенести до «%s»", "let go to move it to “%s”"},
	"dragAddTo":  {"отпусти — добавить в «%s»", "відпусти — додати до «%s»", "let go to add it to “%s”"},
	"dragSaved":  {"новый порядок сохранён", "новий порядок збережено", "new order saved"},
	"movedTo":    {"«%s» перенесён в «%s»", "«%s» перенесено до «%s»", "“%s” moved to “%s”"},
	"pickCopy":   {"копировать", "копіювати", "copy"},
	"pickMove":   {"перенести", "перенести", "move"},
	"pickDel":    {"удалить отсюда", "видалити звідси", "delete from here"},
	// shuffling a playlist itself (2.20)
	"pickShuffle":  {"перемешать плейлист", "перемішати плейлист", "shuffle the playlist"},
	"shufAsk":      {"перемешать порядок треков в «%s» (%d)? Плейлист сохранится в новом порядке", "перемішати порядок треків у «%s» (%d)? Плейлист збережеться в новому порядку", "shuffle the order of “%s” (%d tracks)? The playlist is saved in the new order"},
	"shufDone":     {"«%s» перемешан", "«%s» перемішано", "“%s” shuffled"},
	"shufOwnOnly":  {"перемешать можно только свой плейлист (для очереди есть режим shuffle)", "перемішати можна лише свій плейлист (для черги є режим shuffle)", "only your own playlists can be shuffled (the queue has the shuffle mode)"},
	"shufTooShort": {"в плейлисте меньше двух треков", "у плейлисті менше двох треків", "the playlist has fewer than two tracks"},
	"h.saveList":   {"дважды на открытом альбоме / плейлисте — сохранить себе", "двічі на відкритому альбомі / плейлисті — зберегти собі", "twice on an opened album / playlist — save it to yours"},
}
