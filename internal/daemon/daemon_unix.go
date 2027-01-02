//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package daemon

import (
	"os/exec"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
