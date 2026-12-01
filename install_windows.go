//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const appPathsKey = `Software\Microsoft\Windows\CurrentVersion\App Paths\`

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "BlankCloud")
}

func commandsInstalled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, appPathsKey+"blankcloud.exe", registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	p, _, err := k.GetStringValue("")
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

func installOS() error {
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	main := filepath.Join(dir, "blankcloud.exe")
	if err := copySelf(main); err != nil {
		return err
	}
	// bcd.exe = hard link to the same file (no extra disk space); copy if links are unsupported
	short := filepath.Join(dir, "bcd.exe")
	os.Remove(short + ".old")
	os.Rename(short, short+".old")
	if err := os.Link(main, short); err != nil {
		data, err := os.ReadFile(main)
		if err != nil {
			return err
		}
		if err := os.WriteFile(short, data, 0o755); err != nil {
			return err
		}
	}

	// Win+R looks commands up in "App Paths"
	for name, target := range map[string]string{"blankcloud.exe": main, "bcd.exe": short} {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, appPathsKey+name, registry.SET_VALUE)
		if err != nil {
			return err
		}
		k.SetStringValue("", target)
		k.SetStringValue("Path", dir)
		k.Close()
	}

	// typing the command in cmd / PowerShell needs the folder in the user PATH
	if err := editUserPath(func(parts []string) []string {
		for _, p := range parts {
			if strings.EqualFold(filepath.Clean(p), dir) {
				return parts
			}
		}
		return append(parts, dir)
	}); err != nil {
		return err
	}
	broadcastEnvChange()
	return nil
}

func uninstallOS() error {
	dir := installDir()
	for _, name := range []string{"blankcloud.exe", "bcd.exe"} {
		registry.DeleteKey(registry.CURRENT_USER, appPathsKey+name)
	}
	editUserPath(func(parts []string) []string {
		out := parts[:0]
		for _, p := range parts {
			if !strings.EqualFold(filepath.Clean(p), dir) {
				out = append(out, p)
			}
		}
		return out
	})
	broadcastEnvChange()
	for _, f := range []string{"bcd.exe", "blankcloud.exe", "bcd.exe.old", "blankcloud.exe.old"} {
		p := filepath.Join(dir, f)
		if os.Remove(p) != nil {
			os.Rename(p, p+".del") // running right now: leave it renamed, it's not in PATH anymore
		}
	}
	os.Remove(dir)
	return nil
}

func editUserPath(fn func([]string) []string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	cur, typ, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	var parts []string
	for _, p := range strings.Split(cur, ";") {
		if strings.TrimSpace(p) != "" {
			parts = append(parts, p)
		}
	}
	nv := strings.Join(fn(parts), ";")
	if nv == cur {
		return nil
	}
	if typ == registry.SZ {
		return k.SetStringValue("Path", nv)
	}
	return k.SetExpandStringValue("Path", nv) // keep %VARS% working
}

// tell Explorer (Win+R) and new terminals that the environment changed
func broadcastEnvChange() {
	env, _ := syscall.UTF16PtrFromString("Environment")
	var res uintptr
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		0xFFFF, 0x001A, 0, uintptr(unsafe.Pointer(env)), 0x0002, 3000, uintptr(unsafe.Pointer(&res)))
}
