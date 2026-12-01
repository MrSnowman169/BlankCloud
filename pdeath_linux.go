//go:build linux

package main

import (
	"os/exec"
	"syscall"
)

// child (mpv / yt-dlp) gets SIGTERM if BlankCloud dies, so music never keeps playing orphaned
func setPdeathsig(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM} }
