package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNOTEG} }
func autostartOS(name, exe, home, action string) (bool, error) {
	dir, e := os.UserHomeDir()
	if e != nil {
		return false, e
	}
	return rcAutostart(filepath.Join(dir, "lib"), name, exe, home, action)
}
