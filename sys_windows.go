//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const isWindows = true

func ipcPath() string { return fmt.Sprintf(`\\.\pipe\blankcloud-%d`, os.Getpid()) }

func dialIPC(p string) (io.ReadWriteCloser, error) {
	t := 300 * time.Millisecond
	return winio.DialPipe(p, &t)
}

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// enableVT turns on ANSI escape processing for the classic Windows console.
func enableVT() {
	for _, h := range []windows.Handle{windows.Stdout, windows.Stderr} {
		var m uint32
		if windows.GetConsoleMode(h, &m) == nil {
			windows.SetConsoleMode(h, m|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
		}
	}
	windows.SetConsoleOutputCP(65001)
	windows.SetConsoleCP(65001)
}

// classic conhost (cmd.exe / powershell.exe window) — not Windows Terminal, ConEmu, VS Code etc.
func isLegacyConsole() bool {
	for _, v := range []string{"WT_SESSION", "TERM_PROGRAM", "ConEmuPID", "ALACRITTY_LOG", "WEZTERM_PANE"} {
		if os.Getenv(v) != "" {
			return false
		}
	}
	return true
}

var (
	jobOnce sync.Once
	killJob windows.Handle
)

// killWithParent puts the child into a Job Object that dies with our process:
// closing the console window with X otherwise leaves mpv playing invisibly.
// Children of mpv (yt-dlp) join the job automatically.
func killWithParent(c *exec.Cmd) {
	jobOnce.Do(func() {
		j, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
			BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
		}
		if _, err := windows.SetInformationJobObject(j, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(j)
			return
		}
		killJob = j
	})
	if killJob == 0 || c.Process == nil {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid))
	if err != nil {
		return
	}
	windows.AssignProcessToJobObject(killJob, h)
	windows.CloseHandle(h)
}

// systemLang guesses ru / uk / en from the Windows UI language
func systemLang() string {
	r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	switch r & 0x3FF { // primary language id
	case 0x19:
		return "ru"
	case 0x22:
		return "uk"
	}
	return "en"
}
