package main

// strings of the visualizer modes (settings → Equalizer)
func init() {
	for k, v := range trViz {
		tr[k] = v
	}
}

var trViz = map[string][3]string{
	"s.eq":         {"Визуализатор", "Візуалізатор", "Visualizer"},
	"s.eq.orb":     {"Пульсар", "Пульсар", "Pulsar"},
	"s.eq.bars":    {"стандартный", "стандартний", "standard"},
	"s.eq.classic": {"стандартный", "стандартний", "standard"},
}
