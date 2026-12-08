//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func assocSupported() bool { return runtime.GOOS == "linux" }

// associateAudio makes BlankCloud the program audio files open with: a desktop entry
// of the user (no root) and xdg-mime pointing every audio type at it.
func associateAudio() error {
	if !assocSupported() {
		return errors.New("linux / windows only")
	}
	target := assocTarget()
	if target == "" {
		return errors.New("blankcloud binary not found")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".local", "share", "applications")
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		dir = filepath.Join(d, "applications")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(target) + `"`
	execLine, terminal := quoted+" %F", "true"
	if t := terminalFor(); t != "" {
		execLine, terminal = t+quoted+" %F", "false"
	}
	mimes := assocMimes()
	entry := "[Desktop Entry]\nType=Application\nName=BlankCloud\nGenericName=Music Player\nComment=Terminal music player\n" +
		"Exec=" + execLine + "\nTerminal=" + terminal + "\nIcon=multimedia-audio-player\nCategories=AudioVideo;Audio;Player;\n" +
		"MimeType=" + strings.Join(mimes, ";") + ";\nNoDisplay=false\n"
	if err := os.WriteFile(filepath.Join(dir, "blankcloud.desktop"), []byte(entry), 0o644); err != nil {
		return err
	}
	if _, err := exec.LookPath("xdg-mime"); err != nil {
		return errors.New("xdg-mime not found (install xdg-utils)")
	}
	if out, err := exec.Command("xdg-mime", append([]string{"default", "blankcloud.desktop"}, mimes...)...).CombinedOutput(); err != nil {
		return errors.New(firstLine(string(out)) + " " + err.Error())
	}
	exec.Command("update-desktop-database", dir).Run() // not everywhere, and not required
	return nil
}
