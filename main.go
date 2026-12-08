package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var prog *tea.Program

func main() {
	// keep the Go heap tiny: aggressive GC + soft memory cap
	debug.SetGCPercent(40)
	debug.SetMemoryLimit(24 << 20)

	cfg := loadConfig()
	if cfg.Lang == "" {
		setLang(systemLang()) // before the first-run language choice
	} else {
		setLang(cfg.Lang)
	}
	enableVT()
	initGlyphs()
	setCustomTheme(cfg.Custom)
	applyTheme(cfg.Theme)
	loadKeys(cfg.Keys)

	for _, a := range os.Args[1:] {
		switch a {
		case "--setup", "-s":
			cfg.SetupDone = false
		case "--install":
			installCommands()
			return
		case "--uninstall":
			purge := slices.Contains(os.Args, "--purge") || askPurge()
			uninstallCommands(purge)
			return
		case "--update":
			updateNow()
			return
		case "--version", "-v":
			fmt.Println(AppName, "v"+AppVersion)
			return
		case "--help", "-h":
			fmt.Println(AppName + T("cliHelp"))
			return
		}
	}
	if !cfg.SetupDone {
		runSetup(cfg)
	}
	lipgloss.SetColorProfile(termenv.TrueColor)

	lib := loadLibrary()
	m := newModel(cfg, lib)
	lowPerfOn = cfg.LowPerf
	if !cfg.NoIntro && !cfg.LowPerf {
		m.anim = newAnim(cfg, false)
	}
	// own signal handling: closing the window (X) plays a short farewell first
	prog = tea.NewProgram(app{m}, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithoutSignalHandler())
	watchClose()
	cleanupUpdate()                                  // the file the last update left behind
	startPresence()                                  // Discord status (only with a client ID and the option on)
	startMPRIS(func(msg any) { prog.Send(msg) })     // Linux: media keys and the desktop's media widget
	startLink(cfg, func(msg any) { prog.Send(msg) }) // the paired phone: remote control, karaoke, handoff
	if !cfg.NoAutoUpdate && AppVersion != "dev" {
		go autoUpdate(func(s string) { prog.Send(statusMsg(s)) })
	}

	pl, err := NewPlayer(cfg, func(msg any) { prog.Send(msg) })
	if err != nil {
		m.setStatus(errMsg(err.Error()))
	} else {
		m.player = pl
	}

	restoreIcon := setWindowIcon() // BlankCloud icon in Alt+Tab / taskbar while running
	_, runErr := prog.Run()
	if !windowClosing.Load() { // the closing window can't take messages any more (it would hang)
		restoreIcon()
	}
	stopPresence()
	stopMPRIS()
	stopLink()
	pl.Close()
	cfg.Save()
	lib.Save()
	if runErr != nil {
		fmt.Println(Tf("runErr", runErr))
		os.Exit(1)
	}
}
