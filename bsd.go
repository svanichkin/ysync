//go:build freebsd || openbsd || netbsd || dragonfly

package main

func autostartOS(name, exe, home, action string) (bool, error) {
	return desktopAutostart(name, exe, home, action)
}
