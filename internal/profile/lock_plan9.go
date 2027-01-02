package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/svanichkin/yggsync/plan9lock"
)

func Readonly(e error) bool { return e != nil && strings.Contains(e.Error(), "read only") }
func Lock(home, name string) (*os.File, error) {
	f, e := plan9lock.Open(filepath.Join(home, name))
	if errors.Is(e, plan9lock.ErrBusy) {
		return nil, ErrBusy
	}
	return f, e
}
