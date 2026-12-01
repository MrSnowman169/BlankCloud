//go:build !linux && !windows

package main

import "os/exec"

func setPdeathsig(c *exec.Cmd) {}
