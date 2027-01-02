package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// One guarded rc hook serves all profiles. Disabling the last entry leaves
// the hook inert, avoiding a rewrite of the user's login script.
const rcHook = "for (entry in $home/lib/ysync/ysync-*.rc) if (test -f $entry) . $entry"

func rcAutostart(lib, name, exe, home, action string) (bool, error) {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	path := filepath.Join(lib, "ysync", name+".rc")
	command := quote(exe) + " -home " + quote(home) + " -d\n"
	if action == "disable" {
		return autostartFile(path, command, action)
	}
	enabled, e := autostartFile(path, command, "status")
	if e != nil || (!enabled && action == "status") {
		return false, e
	}
	profile := filepath.Join(lib, "profile")
	info, e := os.Lstat(profile)
	if e == nil && !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular login script", profile)
	}
	if e != nil && !os.IsNotExist(e) {
		return false, e
	}
	data, e := os.ReadFile(profile)
	if e != nil && !os.IsNotExist(e) {
		return false, e
	}
	hooked := strings.Contains("\n"+string(data)+"\n", "\n"+rcHook+"\n")
	if action == "status" {
		return enabled && hooked, nil
	}
	if !hooked {
		if e = os.MkdirAll(lib, 0700); e != nil {
			return false, e
		}
		f, e := os.OpenFile(profile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return false, e
		}
		_, e = f.WriteString("\n" + rcHook + "\n")
		if e = errors.Join(e, f.Sync(), f.Close()); e != nil {
			return false, e
		}
	}
	return autostartFile(path, command, "enable")
}
