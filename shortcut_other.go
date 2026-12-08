//go:build !windows

package main

import "errors"

// desktopShortcut is Windows-only: the row is not shown in the settings elsewhere.
func desktopShortcut() error { return errors.New("windows only") }
