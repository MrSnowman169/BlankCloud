//go:build !windows

package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const isWindows = false

func ipcPath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("blankcloud-%d.sock", os.Getpid()))
}

func dialIPC(p string) (io.ReadWriteCloser, error) { return net.Dial("unix", p) }

func hideWindow(c *exec.Cmd) { setPdeathsig(c) }

// killWithParent: on Unix this is done by Pdeathsig (Linux) set before start.
func killWithParent(c *exec.Cmd) {}

func enableVT() {}

// the bare Linux text console (no X/Wayland) has a tiny font: use the safe glyph set there
func isLegacyConsole() bool { return os.Getenv("TERM") == "linux" }

// systemLang guesses ru / uk / en from LANG / LC_ALL
func systemLang() string {
	l := os.Getenv("LC_ALL")
	if l == "" {
		l = os.Getenv("LANG")
	}
	switch {
	case strings.HasPrefix(l, "ru"):
		return "ru"
	case strings.HasPrefix(l, "uk"):
		return "uk"
	}
	return "en"
}
