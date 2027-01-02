package daemon

import (
	"bytes"
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacAgentEntry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	home := filepath.Join(t.TempDir(), "a & b")
	name := agentLabel(home)
	const exe = "/tmp/X & Y/Desktop/ysync"
	a, err := newAgent(name, exe, home)
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"out", "err"} {
		want := filepath.Join(home, "ysync."+ext)
		if LogPath(home, ext) != want || !strings.Contains(a.content, "<string>"+xmlEscape(want)+"</string>") {
			t.Fatalf("missing profile log %s in %s", want, a.content)
		}
	}
	if _, err := autostartFile(a.path, a.content, "enable"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/plutil", "-lint", a.path).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if !strings.Contains(a.content, "<key>SuccessfulExit</key><false/>") || !strings.Contains(a.content, "<key>ThrottleInterval</key><integer>10</integer>") {
		t.Fatal("missing restart policy")
	}
	if ok, err := autostartOS(name, exe, home, "status"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	start, end := strings.Index(a.content, "<key>KeepAlive"), strings.Index(a.content, "<key>StandardOutPath")
	different := a.content[:start] + a.content[end:]
	if err := os.WriteFile(a.path, []byte(different), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"status", "enable", "disable"} {
		if _, err := autostartOS(name, exe, home, action); err == nil {
			t.Fatal("accepted different agent", action)
		}
		if data, err := os.ReadFile(a.path); err != nil || string(data) != different {
			t.Fatal("changed existing agent", action)
		}
	}
	if err := os.Remove(a.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, a.path); err != nil {
		t.Fatal(err)
	}
	if _, err := autostartOS(name, exe, home, "enable"); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestDaemonExitDiagnostics(t *testing.T) {
	home := t.TempDir()
	marker := filepath.Join(home, "daemon.pid")
	if err := os.WriteFile(marker, []byte("1234"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runDaemon(context.Background(), home, log.New(&out, "", 0)); err == nil {
		t.Fatal("missing identity")
	}
	for _, line := range []string{"previous daemon pid=1234 ended without shutdown", "starting pid=", "stopped pid=", "reason="} {
		if !strings.Contains(out.String(), line) {
			t.Fatal(out.String())
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("stale marker", err)
	}
}
