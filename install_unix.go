//go:build !windows

package main

import (
	"os"
	"path/filepath"
)

func installDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin")
}

func commandsInstalled() bool {
	_, err := os.Stat(filepath.Join(installDir(), "blankcloud"))
	return err == nil
}

func installOS() error {
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := copySelf(filepath.Join(dir, "blankcloud")); err != nil {
		return err
	}
	short := filepath.Join(dir, "bcd")
	os.Remove(short)
	return os.Symlink("blankcloud", short)
}

func uninstallOS() error {
	dir := installDir()
	os.Remove(filepath.Join(dir, "bcd"))
	return os.Remove(filepath.Join(dir, "blankcloud"))
}
