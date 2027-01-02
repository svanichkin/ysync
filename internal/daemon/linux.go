//go:build linux

package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func systemdQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$").Replace(s) + `"`
}
func newAgent(name, exe, home string) (fileAgent, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return fileAgent{}, err
	}
	target := name + ".service"
	content := fmt.Sprintf(`[Unit]
Description=ysync
[Service]
Type=simple
ExecStart=%s -home %s --daemon
Restart=on-failure
RestartSec=10
[Install]
WantedBy=default.target
`, systemdQuote(exe), systemdQuote(home))
	return fileAgent{control: systemctl, path: filepath.Join(config, "systemd", "user", target), target: target, home: home, content: content}, nil
}
func systemctl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if e != nil {
		if x, ok := e.(*exec.ExitError); ok {
			// systemctl can return EXIT_PROGRAM_OR_SERVICE_STATUS_UNKNOWN
			// when queried before the unit has been installed.
			if args[0] == "show" && x.ExitCode() == 4 && strings.TrimSpace(string(out)) == "not-found" {
				return "not-found", nil
			}
			return "", fmt.Errorf("systemctl %s: %w: %s", args[0], e, x.Stderr)
		}
		return "", e
	}
	return strings.TrimSpace(string(out)), nil
}
func (a fileAgent) loaded() (bool, error) {
	load, e := a.control("show", a.target, "-p", "LoadState", "--value")
	if e != nil || load == "not-found" {
		return false, e
	}
	path, e := a.control("show", a.target, "-p", "FragmentPath", "--value")
	if e != nil {
		return false, e
	}
	if path != "" && path != a.path {
		return false, fmt.Errorf("different unit at %s", path)
	}
	state, e := a.control("show", a.target, "-p", "ActiveState", "--value")
	return state != "inactive" && state != "failed", e
}
func (a fileAgent) unload() error { _, e := a.control("stop", a.target); return e }
func (a fileAgent) launch() error {
	if _, e := a.control("daemon-reload"); e != nil {
		return e
	}
	_, e := a.control("enable", "--now", a.target)
	return e
}
func (a fileAgent) remove() error {
	if _, e := a.control("disable", a.target); e != nil {
		return e
	}
	if _, e := autostartFile(a.path, a.content, "disable"); e != nil {
		return e
	}
	_, e := a.control("daemon-reload")
	return e
}
func autostartOS(name, exe, home, action string) (bool, error) {
	a, e := newAgent(name, exe, home)
	if e != nil {
		return false, e
	}
	exists, e := autostartFile(a.path, a.content, "status")
	if e != nil {
		return false, e
	}
	desktop, e := desktopAutostart(name, exe, home, "status")
	if e != nil {
		return false, e
	}
	if desktop && exists {
		return false, fmt.Errorf("both systemd and XDG entries exist for %s", name)
	}
	if !exists {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		_, sockErr := os.Stat(filepath.Join(dir, "systemd", "private"))
		_, cmdErr := exec.LookPath("systemctl")
		if desktop || dir == "" || sockErr != nil || cmdErr != nil {
			return desktopAutostart(name, exe, home, action)
		}
	}
	return agentAutostart(name, exe, home, action)
}
