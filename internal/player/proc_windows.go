//go:build windows

package player

import (
	"os/exec"
	"syscall"
)

// hideWindow suppresses the transient console window when spawning ffmpeg/ffprobe on Windows.
func hideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
