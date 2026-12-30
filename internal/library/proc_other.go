//go:build !windows

package library

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}
