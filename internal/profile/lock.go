//go:build !plan9

package profile

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func Readonly(err error) bool { return errors.Is(err, syscall.EROFS) }
func Lock(home, name string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(home, name), os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, e
	}
	if e = tryLock(f); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}
