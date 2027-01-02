package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxStartup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	home := filepath.Join(dir, "a b%$x")
	if e := os.Mkdir(home, 0700); e != nil {
		t.Fatal(e)
	}
	name := agentLabel(home)
	const exe = "/opt/a b/ysync"
	a, e := newAgent(name, exe, home)
	if e != nil {
		t.Fatal(e)
	}
	for _, part := range []string{`ExecStart="/opt/a b/ysync" -home "` + dir + `/a b%%$$x" --daemon`, "Restart=on-failure", "RestartSec=10"} {
		if !strings.Contains(a.content, part) {
			t.Fatal(a.content)
		}
	}
	for _, action := range []string{"enable", "status", "disable"} {
		ok, e := autostartOS(name, exe, home, action)
		if e != nil || ok != (action != "disable") {
			t.Fatal(action, ok, e)
		}
	}
	if e = os.MkdirAll(filepath.Dir(a.path), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(a.path, []byte("foreign"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = autostartOS(name, exe, home, "disable"); e == nil {
		t.Fatal("foreign unit accepted")
	}
}

func TestSystemdRetryStop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	exe, _ := os.Executable()
	a, e := newAgent(agentLabel(home), exe, home)
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("UNIT", a.path)
	t.Setenv("TRACE", filepath.Join(home, "trace"))
	const fake = `#!/bin/sh
test "$1" = --user || exit 1
echo "$2" >> "$TRACE"
case "$2:$5" in
show:LoadState) if test -f "$UNIT"; then echo loaded; else echo not-found; exit 4; fi ;;
show:FragmentPath) echo "$UNIT" ;;
show:ActiveState) echo activating ;;
stop:) exit 0 ;;
*) exit 1 ;;
esac
`
	if e = os.WriteFile(filepath.Join(home, "systemctl"), []byte(fake), 0700); e != nil {
		t.Fatal(e)
	}
	if loaded, e := a.loaded(); e != nil || loaded {
		t.Fatal(loaded, e)
	}
	if _, e = autostartFile(a.path, a.content, "enable"); e != nil {
		t.Fatal(e)
	}
	if state, e := daemonState(home); e != nil || state != "waiting" {
		t.Fatal(state, e)
	}
	if state, e := a.change("stop", true); e != nil || state != "stopped" {
		t.Fatal(state, e)
	}
	trace, e := os.ReadFile(os.Getenv("TRACE"))
	if e != nil || !strings.HasSuffix(string(trace), "stop\n") {
		t.Fatal(string(trace), e)
	}
	if exists, e := autostartFile(a.path, a.content, "status"); e != nil || !exists {
		t.Fatal(exists, e)
	}
}
