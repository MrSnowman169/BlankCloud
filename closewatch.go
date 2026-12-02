package main

import (
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

// windowClosing: the window is going away — main must not talk to it any more
var windowClosing atomic.Bool

// watchClose: the terminal window is being closed (X button, logoff, shutdown —
// on Windows CTRL_CLOSE_EVENT arrives as SIGTERM; SIGHUP on Unix). The program
// shows a short farewell, quits, and main saves everything and stops mpv.
// The Go runtime keeps the Windows close handler blocked until main returns,
// so the cleanup always finishes (Windows allows ~5 s).
func watchClose() {
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGHUP, os.Interrupt)
	go func() {
		for s := range ch {
			if s == os.Interrupt {
				prog.Quit()
				continue
			}
			windowClosing.Store(true)
			prog.Send(closeMsg{})
			go func() { // never wait longer than the farewell
				time.Sleep(closeOnXDur + 400*time.Millisecond)
				prog.Quit()
			}()
		}
	}()
}
