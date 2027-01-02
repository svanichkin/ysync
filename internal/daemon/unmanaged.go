//go:build !darwin && !linux && !windows

package daemon

func managedControl(home, action string) (string, bool, error) { return "", false, nil }

func managerPending(string) (bool, error) { return false, nil }
