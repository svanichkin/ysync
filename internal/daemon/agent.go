//go:build linux || darwin

package daemon

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/svanichkin/ysync/internal/profile"
)

type fileAgent struct {
	control                             func(...string) (string, error)
	path, home, domain, target, content string
}

func (a fileAgent) change(action string, exists bool) (string, error) {
	lock, err := profile.Lock(a.home, "service.lock")
	if err != nil {
		return "", err
	}
	defer lock.Close()
	// The entry may have changed while another command held the lock.
	current, err := autostartFile(a.path, a.content, "status")
	if err != nil {
		return "", err
	}
	if current != exists {
		return "", errors.New("login entry changed, retry")
	}
	loaded, err := a.loaded()
	if err != nil {
		return "", err
	}
	active, err := supervisedOrRunning(a.home)
	if err != nil {
		return "", err
	}
	if loaded && exists && active && (action == "start" || action == "enable") {
		return directControl(a.home, "status")
	}
	// Stop through the normal token protocol, including a detached
	// daemon that predates registration. Unloading also cancels pending retries.
	if active && (action != "disable" || loaded) {
		if _, err := directControl(a.home, "stop"); err != nil {
			return "", err
		}
	}
	if loaded {
		if err := a.unload(); err != nil {
			return "", err
		}
	}
	if action == "stop" {
		return "stopped", nil
	}
	if action == "disable" {
		err := a.remove()
		if loaded && active {
			state, e := directControl(a.home, "start")
			return state, errors.Join(err, e)
		}
		return "", err
	}
	previous, _ := os.ReadFile(filepath.Join(a.home, "daemon.ready"))
	if !exists {
		_, err = autostartFile(a.path, a.content, "enable")
	}
	if err == nil {
		err = a.launch()
	}
	if err != nil {
		// Never abandon a working detached daemon on a service failure.
		if registered, e := a.loaded(); e == nil && !registered {
			if !exists {
				e = a.remove()
			}
			err = errors.Join(err, e)
			if active {
				_, e = directControl(a.home, "start")
				err = errors.Join(err, e)
			}
		}
		return "", err
	}
	// Enabling is complete when the manager accepts the login entry.
	// Readiness is tracked separately by Snapshot, even during a long scan.
	if action == "enable" {
		return "enabled", nil
	}
	return awaitDaemon(a.home, previous, nil)
}

func agentAutostart(name, exe, home, action string) (bool, error) {
	a, err := newAgent(name, exe, home)
	if err != nil {
		return false, err
	}
	exists, err := autostartFile(a.path, a.content, "status")
	if err != nil || action == "status" || (!exists && action == "disable") {
		return exists, err
	}
	_, err = a.change(action, exists)
	return action == "enable" && err == nil, err
}

func managedControl(home, action string) (string, bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", false, err
	}
	a, err := newAgent(agentLabel(home), exe, home)
	if err != nil {
		return "", false, err
	}
	exists, err := autostartFile(a.path, a.content, "status")
	if err != nil || !exists {
		return "", false, err
	}
	state, err := a.change(action, exists)
	return state, true, err
}

func managerPending(home string) (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	a, err := newAgent(agentLabel(home), exe, home)
	if err != nil {
		return false, err
	}
	if exists, e := autostartFile(a.path, a.content, "status"); e != nil || !exists {
		return false, e
	}
	return a.loaded()
}
