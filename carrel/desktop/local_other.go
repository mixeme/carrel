//go:build !windows

package main

import "os/exec"

// hideWindow does nothing where there is no console window to hide.
func hideWindow(cmd *exec.Cmd) {}
