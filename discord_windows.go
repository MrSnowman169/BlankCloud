//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
)

// dialDiscord opens Discord's named pipe \\.\pipe\discord-ipc-<i>
func dialDiscord(i int) (io.ReadWriteCloser, error) {
	f, err := os.OpenFile(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i), os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return f, nil
}
