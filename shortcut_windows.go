//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// desktopShortcut puts "BlankCloud.lnk" on the user's desktop (Settings → System).
// The shortcut starts the installed copy when there is one (it survives updates and
// moving the downloaded file), otherwise the file that is running now.
//
// A .lnk can only be written through the shell's COM object; PowerShell is on every
// supported Windows, so it does the COM call. Paths go in through the environment,
// never through the command line, so no quoting can break on odd user names.
func desktopShortcut() error {
	target := selfPath()
	if commandsInstalled() {
		target = filepath.Join(installDir(), "blankcloud.exe")
	}
	if target == "" {
		return errors.New("blankcloud.exe not found")
	}
	const script = `$ErrorActionPreference='Stop';` +
		`$d=[Environment]::GetFolderPath('Desktop');` + // follows OneDrive redirection
		`$s=(New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $d 'BlankCloud.lnk'));` +
		`$s.TargetPath=$env:BC_LNK_TARGET;` +
		`$s.WorkingDirectory=(Split-Path $env:BC_LNK_TARGET);` +
		`$s.IconLocation=$env:BC_LNK_TARGET+',0';` +
		`$s.Description='BlankCloud';` +
		`$s.Save()`
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.Env = append(os.Environ(), "BC_LNK_TARGET="+target)
	hideWindow(c)
	out, err := c.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			if i := strings.IndexByte(msg, '\n'); i > 0 {
				msg = msg[:i]
			}
			return errors.New(msg)
		}
		return err
	}
	return nil
}
