package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/svanichkin/yggsync/plan9lock"
)

func detach(cmd *exec.Cmd)  { cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNOTEG} }
func readonly(e error) bool { return e != nil && strings.Contains(e.Error(), "read only") }
func profileLock(home, name string) (*os.File, error) {
	f, e := plan9lock.Open(filepath.Join(home, name))
	if errors.Is(e, plan9lock.ErrBusy) {
		return nil, errBusy
	}
	return f, e
}
func autostartOS(name, exe, home, action string) (bool, error) {
	dir, e := os.UserHomeDir()
	if e != nil {
		return false, e
	}
	return rcAutostart(filepath.Join(dir, "lib"), name, exe, home, action)
}
