package daemon

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/svanichkin/ysync/internal/engine"
)

// Use the worker lock before trusting readiness or peer files left by a crash.
func inspect(home string) (state string, canReport bool, err error) {
	active, err := running(home)
	if err != nil {
		return "", false, err
	}
	if active {
		b, e := os.ReadFile(filepath.Join(home, "daemon.ready"))
		if e != nil && !os.IsNotExist(e) {
			return "", false, e
		}
		if len(b) == 0 || strings.HasPrefix(string(b), "waiting:") {
			// The worker removes old reports before writing its waiting marker.
			// A supervisor alone or a lock without a marker proves no peer count.
			return "waiting", len(b) > 0, nil
		}
		return "running", true, nil
	}
	if pending, e := supervisedOrRunning(home); e != nil || pending {
		return "waiting", false, e
	}
	if pending, e := managerPending(home); e != nil || pending {
		return "waiting", false, e
	}
	return "stopped", false, nil
}

func daemonState(home string) (string, error) {
	state, _, err := inspect(home)
	return state, err
}

func Snapshot(home string) (string, *engine.Diagnostics, error) {
	state, canReport, err := inspect(home)
	return state, ReadDiagnostics(home, canReport), err
}
