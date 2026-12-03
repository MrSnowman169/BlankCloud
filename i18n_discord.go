package main

// strings of the Discord status, the low-perf mode and the random phrases: ru, uk, en
func init() {
	for k, v := range trDiscord {
		tr[k] = v
	}
}

var trDiscord = map[string][3]string{
	"s.hDiscord":  {"DISCORD", "DISCORD", "DISCORD"},
	"s.discord":   {"Активность «Слушает в BlankCloud»", "Активність «Слухає в BlankCloud»", "“Listening to BlankCloud” status"},
	"s.discOn":    {"вкл (обложка и таймкод)", "увімк (обкладинка і таймкод)", "on (cover and timer)"},
	"s.discPh":    {"Фразы в статусе", "Фрази в статусі", "Phrases in the status"},
	"s.discPhOn":  {"вкл (своя фраза на каждый трек)", "увімк (своя фраза на кожен трек)", "on (a line for each track)"},
	"s.lowperf":   {"Режим low-perf (без анимаций)", "Режим low-perf (без анімацій)", "Low-perf mode (no animations)"},
	"s.lowperfOn": {"вкл (всё статично)", "увімк (усе статично)", "on (everything still)"},

	"dc.ph0": {"Ловит бит", "Ловить біт", "Catching the beat"},
	"dc.ph1": {"Громкость на максимуме, соседи в курсе", "Гучність на максимумі, сусіди в курсі", "Volume maxed, neighbors informed"},
	"dc.ph2": {"Слушаю в BlankCloud на полную катушку", "Слухаю в BlankCloud на повну", "Listening in BlankCloud at full throttle"},
	"dc.ph3": {"Пульсар горит, я тоже", "Пульсар горить, я теж", "Pulsar is on fire, so am I"},
	"dc.ph4": {"Гоняю плейлист, не отвлекайте", "Ганяю плейлист, не відволікайте", "Running the playlist, don't disturb"},
	"dc.ph5": {"Дыхание под треки: вдох на бит, выдох на припев", "Дихання під треки: вдих на біт, видих на приспів", "Breathing with the tracks: inhale on the beat, exhale on the chorus"},
	"dc.ph6": {"В плейлисте ещё треки, прогресс идёт", "У плейлисті ще треки, прогрес іде", "More tracks in the playlist, progress continues"},
	"dc.ph7": {"Смотрю в консоль, как в матрицу", "Дивлюся в консоль, як у матрицю", "Staring at the console like the Matrix"},
	"dc.ph8": {"Караоке в терминале: подпевать можно", "Караоке в терміналі: підспівувати можна", "Karaoke in the terminal: singing along allowed"},
	"dc.ph9": {"Волна унесла дальше, слушаю похожее", "Хвиля понесла далі, слухаю схоже", "The wave carried me further, listening to similar"},
}
