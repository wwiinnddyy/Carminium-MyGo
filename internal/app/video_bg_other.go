//go:build !windows

package app

import "os/exec"

func hideVideoWindow(_ *exec.Cmd) {}
