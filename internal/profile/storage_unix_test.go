//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package profile

import (
	"os"
	"syscall"
	"testing"
)

func TestReadonlyVolume(t *testing.T) {
	if !Readonly(&os.PathError{Op: "open", Path: "config.json", Err: syscall.EROFS}) || Readonly(os.ErrPermission) {
		t.Fatal("read-only classification")
	}
}
