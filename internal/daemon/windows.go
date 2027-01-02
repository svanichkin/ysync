//go:build windows

package daemon

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

func loginEntry(name, exe, home, action string) (bool, error) {
	command := syscall.EscapeArg(exe) + " -home " + syscall.EscapeArg(home) + " -d"
	// Windows documents a 260-character limit for Run commands.
	if n := len(utf16.Encode([]rune(command))); action == "enable" && n > 260 {
		return false, fmt.Errorf("command line is %d characters, limit is 260", n)
	}
	const subkey = `Software\Microsoft\Windows\CurrentVersion\Run`
	var key registry.Key
	var err error
	if action == "enable" {
		key, _, err = registry.CreateKey(registry.CURRENT_USER, subkey, registry.SET_VALUE|registry.QUERY_VALUE)
	} else {
		rights := uint32(registry.QUERY_VALUE)
		if action == "disable" {
			rights |= registry.SET_VALUE
		}
		key, err = registry.OpenKey(registry.CURRENT_USER, subkey, rights)
	}
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	if err == nil && value != command && (action == "enable" || value != strings.TrimSuffix(command, " -d")+" --daemon") {
		return false, fmt.Errorf("different login entry exists for %s", name)
	}
	if action == "enable" {
		err = key.SetStringValue(name, command)
		return err == nil, err
	}
	if action == "disable" && err == nil {
		return false, key.DeleteValue(name)
	}
	return err == nil, nil
}
