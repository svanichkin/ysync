//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func autostartOS(name, exe, home, action string) (bool, error) {
	if action == "enable" && strings.Contains(exe, "=") { // forbidden by the spec
		return false, fmt.Errorf("executable path %q contains '='", exe)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return false, err
	}
	content := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=ysync\nExec=%s -home %s --daemon\nTerminal=false\n",
		desktopQuote(exe), desktopQuote(home))
	return autostartFile(filepath.Join(config, "autostart", name+".desktop"), content, action)
}

// desktopQuote quotes an Exec argument, then doubles every backslash as the
// desktop file string type requires on top of Exec quoting.
func desktopQuote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(s)
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}
