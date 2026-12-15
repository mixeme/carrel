//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps the child's console off the screen: the server writes its
// log to stdout, and an application is expected to have no console of its own.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
