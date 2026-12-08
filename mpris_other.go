//go:build !linux

package main

// Windows and macOS get their media keys through mpv (see player.go)
func startMPRIS(send func(any)) {}
func stopMPRIS()                {}
func mprisSetPos(sec float64)   {}
