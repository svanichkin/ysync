//go:build !plan9

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func readonly(err error) bool { return errors.Is(err, syscall.EROFS) }
func profileLock(home, name string) (*os.File, error) {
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
