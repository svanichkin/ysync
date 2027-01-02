package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Use the worker lock before trusting readiness or peer files left by a crash.
func daemonState(home string) (string, error) {
	active, err := running(home)
	if err != nil {
		return "", err
	}
	if active {
		b, e := os.ReadFile(filepath.Join(home, "daemon.ready"))
		if e != nil && !os.IsNotExist(e) {
			return "", e
		}
		if len(b) == 0 || strings.HasPrefix(string(b), "waiting:") {
			return "waiting", nil
		}
		return "running", nil
	}
	if pending, e := supervisedOrRunning(home); e != nil || pending {
		return "waiting", e
	}
	if pending, e := managerPending(home); e != nil || pending {
		return "waiting", e
	}
	return "stopped", nil
}

func daemonSnapshot(home string) (bool, *diagnostics, error) {
	state, err := daemonState(home)
	if err != nil {
		return false, nil, err
	}
	if state == "waiting" {
		return true, &diagnostics{}, nil
	}
	return state == "running", readDiagnostics(home, state == "running"), nil
}
