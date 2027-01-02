//go:build freebsd || openbsd || netbsd || dragonfly

package daemon

func autostartOS(name, exe, home, action string) (bool, error) {
	return desktopAutostart(name, exe, home, action)
}
