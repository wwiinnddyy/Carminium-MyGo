//go:build windows

package app

import (
	"os/exec"
	"syscall"
)

func hideVideoWindow(cmd *exec.Cmd) {
	if cmd != nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	}
}
