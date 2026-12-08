package main

import "time"

// Interface styles (Settings → Style). A style is a whole look of the program:
// its own layout, frames, effects, karaoke screen and its own greeting and
// farewell. "legacy" is the original interface; the others each live in two
// files, style_<id>.go (the screen) and anim_<id>.go (greeting / farewell).
// Colors always come from the current theme (th), so every theme works with
// every style.

type uiStyle struct {
	id   string // value in config.json
	name string // shown in the settings
	// view draws the whole screen, W × H cells: the main screen, the settings, the
	// help and the karaoke. nil = the legacy interface.
	view func(m *model, W, H int) string
	// anim draws a frame of the greeting / farewell over the interface ui
	// (m.anim says which one and how far it is). nil = the legacy animations.
	anim               func(m *model, ui string, W int) string
	introDur, outroDur time.Duration
}

var uiStyles []uiStyle

// filled in init: the styles' screens use curStyle themselves (settings row)
func init() {
	uiStyles = []uiStyle{
		{id: "legacy", name: "Legacy"},
		{id: "retro", name: "Retro", view: viewRetro, anim: animRetro, introDur: retroIntroDur, outroDur: retroOutroDur},
		{id: "cyber", name: "Cyberpunk", view: viewCyber, anim: animCyber, introDur: cyberIntroDur, outroDur: cyberOutroDur},
		{id: "zen", name: "Zen", view: viewZen, anim: animZen, introDur: zenIntroDur, outroDur: zenOutroDur},
		{id: "cosmos", name: "Cosmos", view: viewCosmos, anim: animCosmos, introDur: cosmosIntroDur, outroDur: cosmosOutroDur},
	}
}

func curStyle(cfg *Config) *uiStyle {
	for i := range uiStyles {
		if uiStyles[i].id == cfg.Style {
			return &uiStyles[i]
		}
	}
	return &uiStyles[0]
}

func stepStyle(cfg *Config, d int) string {
	cur, n := curStyle(cfg), len(uiStyles)
	for i := range uiStyles {
		if &uiStyles[i] == cur {
			return uiStyles[((i+d)%n+n)%n].id
		}
	}
	return uiStyles[0].id
}
