//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package daemon

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDetachedProcessPolicy(t *testing.T) {
	cmd := exec.Command("ysync", "--daemon")
	detach(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatal("child still in terminal session")
	}
	if err := ServiceCommand(t.TempDir(), "install"); err == nil || !strings.Contains(err.Error(), "service") {
		t.Fatal(err)
	}
}
