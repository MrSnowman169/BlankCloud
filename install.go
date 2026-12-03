package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// selfPath returns the real path of the running executable.
func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

// copySelf writes the running binary to dst atomically (tmp + rename),
// which also works when dst is a binary that is currently running.
func copySelf(dst string) error {
	src := selfPath()
	if src == "" {
		return fmt.Errorf("os.Executable failed")
	}
	if a, b := filepath.Clean(src), filepath.Clean(dst); strings.EqualFold(a, b) {
		return nil // already running from the install location
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	out.Close()
	if isWindows {
		// a running .exe can't be overwritten but can be renamed away
		os.Remove(dst + ".old")
		os.Rename(dst, dst+".old")
	}
	return os.Rename(tmp, dst)
}

func installCommands() {
	if err := installOS(); err != nil {
		fmt.Println(cB() + Tf("installFail", err) + cRst)
		return
	}
	fmt.Println(cOK() + " " + T("installed") + cRst)
	if isWindows {
		fmt.Println(cGray() + " " + T("installedW") + cRst)
	} else if !inPath(installDir()) {
		fmt.Println(cGray() + " " + T("installPath") + cRst)
	}
}

// uninstallCommands removes the commands. purge also deletes the data folder
// (playlists, settings, API keys); without it those stay for the next install.
func uninstallCommands(purge bool) {
	if err := uninstallOS(); err != nil {
		fmt.Println(cB() + Tf("installFail", err) + cRst)
		return
	}
	if !purge {
		fmt.Println(cOK() + " " + T("uninstalled") + cRst)
		return
	}
	if err := os.RemoveAll(dataDir()); err != nil {
		fmt.Println(cB() + Tf("installFail", err) + cRst)
		return
	}
	fmt.Println(cOK() + " " + T("uninstalledAll") + cRst)
}

// askPurge asks whether the uninstall should delete the playlists too (default: no)
func askPurge() bool {
	v := strings.ToLower(ask(bufio.NewReader(os.Stdin), T("purgeAsk")))
	return v == "y" || v == "yes" || v == "д" || v == "да" || v == "т" || v == "так"
}

func inPath(dir string) bool {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.EqualFold(filepath.Clean(p), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}
