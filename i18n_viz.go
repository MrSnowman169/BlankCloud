package main

// strings of the visualizer modes (settings → Equalizer)
func init() {
	for k, v := range trViz {
		tr[k] = v
	}
}

var trViz = map[string][3]string{
	"s.eq":         {"Визуализатор", "Візуалізатор", "Visualizer"},
	"s.eq.orb":     {"Пульсар (круглый, под бит)", "Пульсар (круглий, під біт)", "Pulsar (round, to the beat)"},
	"s.eq.bars":    {"полоски под бит", "смужки під біт", "bars to the beat"},
	"s.eq.classic": {"старые полоски", "старі смужки", "classic bars"},
}
