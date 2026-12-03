//go:build !windows

package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
)

// dialDiscord connects to Discord's unix socket discord-ipc-<i> in the runtime dir
func dialDiscord(i int) (io.ReadWriteCloser, error) {
	var lastErr error = fmt.Errorf("no discord-ipc socket")
	for _, dir := range []string{os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("TMPDIR"), "/tmp"} {
		if dir == "" {
			continue
		}
		c, err := net.Dial("unix", filepath.Join(dir, fmt.Sprintf("discord-ipc-%d", i)))
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, lastErr
}
