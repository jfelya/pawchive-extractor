//go:build windows

// Package winproc starts child processes without flashing a console window.
package winproc

import (
	"os/exec"
	"syscall"
)

// Hide marks the command to run without a console window.
func Hide(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}
