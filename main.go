package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"strings"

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

	useSubsonic(cfg.Subsonic)
	barTop = cfg.BarTop

	var files []string
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			files = append(files, a) // audio files / folders to play (also how a file manager starts us)
			continue
		}
		if v, ok := strings.CutPrefix(a, "--music-dir="); ok {
			fmt.Println(setMusicDir(cfg, v))
			return
		}
		switch a {
		case "--bar-top": // the player panel at the top for this run (bar_top in config.json: always)
			barTop = true
		case "--bar-bottom":
			barTop = false
		case "--music-dir":
			v := ""
			if i+1 < len(args) {
				v = args[i+1]
			}
			fmt.Println(setMusicDir(cfg, v))
			return
		case "--subsonic":
			setupSubsonic(cfg)
			return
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
	fresh := !cfg.SetupDone
	if fresh {
		runSetup(cfg)
	}
	lipgloss.SetColorProfile(termenv.TrueColor)

	lib := loadLibrary()
	m := newModel(cfg, lib)
	lowPerfOn = cfg.LowPerf
	m.checkNews(fresh)
	if !cfg.NoIntro && !cfg.LowPerf && !curStyle(cfg).still && len(files) == 0 { // opened with a file: straight to the music
		m.anim = newAnim(cfg, false)
	}
	// own signal handling: closing the window (X) plays a short farewell first
	prog = tea.NewProgram(app{m}, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithoutSignalHandler())
	watchClose()
	cleanupUpdate()                                  // the file the last update left behind
	startPresence()                                  // Discord status (only with a client ID and the option on)
	startMPRIS(func(msg any) { prog.Send(msg) })     // Linux: media keys and the desktop's media widget
	startLink(cfg, func(msg any) { prog.Send(msg) }) // the paired phone: remote control, karaoke, handoff
	if cfg.MPDOn {                                   // mpd clients (mpc, ncmpcpp…) on 127.0.0.1
		if err := startMPD(cfg, func(msg any) { prog.Send(msg) }); err != nil {
			m.setStatus(errMsg(Tf("mpdFail", mpdPort(cfg), err.Error())))
		}
	}
	if !cfg.NoAutoUpdate && AppVersion != "dev" {
		go autoUpdate(func(s string) { prog.Send(statusMsg(s)) })
	}

	pl, err := NewPlayer(cfg, func(msg any) { prog.Send(msg) })
	if err != nil {
		m.setStatus(errMsg(err.Error()))
	} else {
		m.player = pl
	}

	if len(files) > 0 {
		msg := openFilesMsg{p: localPlaylist(files), missing: missingPaths(files)}
		go prog.Send(msg) // also when nothing was found: the error is shown instead of a silent start
	}

	restoreIcon := setWindowIcon() // BlankCloud icon in Alt+Tab / taskbar while running
	_, runErr := prog.Run()
	if !windowClosing.Load() { // the closing window can't take messages any more (it would hang)
		restoreIcon()
	}
	stopPresence()
	stopMPRIS()
	stopLink()
	stopMPD()
	pl.Close()
	cfg.Save()
	lib.Save()
	if runErr != nil {
		fmt.Println(Tf("runErr", runErr))
		os.Exit(1)
	}
}
