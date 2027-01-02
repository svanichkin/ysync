//go:build linux || freebsd || openbsd || netbsd || dragonfly

package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func desktopAutostart(name, exe, home, action string) (bool, error) {
	if action == "enable" && strings.Contains(exe, "=") { // forbidden by the spec
		return false, fmt.Errorf("executable path %q contains '='", exe)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return false, err
	}
	content := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=ysync\nExec=%s -home %s -d\nTerminal=false\n",
		desktopQuote(exe), desktopQuote(home))
	path := filepath.Join(config, "autostart", name+".desktop")
	if action != "enable" {
		legacy := strings.Replace(content, " -d\nTerminal", " --daemon\nTerminal", 1)
		if ok, _ := autostartFile(path, legacy, "status"); ok {
			return autostartFile(path, legacy, action)
		}
	}
	return autostartFile(path, content, action)
}

// desktopQuote quotes an Exec argument, then doubles every backslash as the
// desktop file string type requires on top of Exec quoting.
func desktopQuote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(s)
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}
