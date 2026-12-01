//go:build !windows

package main

// terminal windows on Linux / macOS take their icon from the terminal app itself
func setWindowIcon() func() { return func() {} }
