package daemon

import (
	"errors"
	"github.com/svanichkin/ysync/internal/profile"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestManagedAgentLifecycle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := t.TempDir()
	if err := profile.InitHome(h); err != nil {
		t.Fatal(err)
	}
	a, e := newAgent(agentLabel(h), "/tmp/demo/ysync", h)
	if e != nil {
		t.Fatal(e)
	}
	missing := exec.Command("/bin/sh", "-c", "exit 113").Run()
	var calls []string
	var worker *os.File
	loaded := false
	denied := errors.New("denied")
	failure := "bootstrap"
	a.control = func(args ...string) (string, error) {
		calls = append(calls, args[0])
		if args[0] == failure {
			return "", denied
		}
		if args[0] != "bootstrap" && args[1] != a.target {
			t.Fatal(args)
		}
		switch args[0] {
		case "print":
			if !loaded {
				return "", missing
			}
			return "  path = " + a.path + "\n", nil
		case "enable":
		case "bootstrap":
			if args[1] != a.domain || args[2] != a.path {
				t.Fatal(args)
			}
			if b, e := os.ReadFile(a.path); e != nil || string(b) != a.content {
				t.Fatal(e)
			}
			loaded = true
			worker, e = Lock(h)
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { worker.Close() })
			return "", os.WriteFile(filepath.Join(h, "daemon.ready"), []byte("test"), 0600)
		case "bootout":
			loaded = false
		default:
			t.Fatal(args)
		}
		return "", nil
	}
	if _, e = a.change("enable", false); !errors.Is(e, denied) {
		t.Fatal(e)
	}
	if _, e = os.Stat(a.path); !os.IsNotExist(e) {
		t.Fatal("failed bootstrap left entry")
	}
	failure = ""
	calls = nil
	if s, e := a.change("enable", false); e != nil || s != "enabled" || !slices.Equal(calls, []string{"print", "enable", "bootstrap"}) {
		t.Fatal(s, e, calls)
	}
	calls = nil
	if s, e := a.change("start", true); e != nil || s != "running" || !slices.Equal(calls, []string{"print"}) {
		t.Fatal(s, e, calls)
	}
	worker.Close()
	failure = "bootout"
	if _, e = a.change("stop", true); !errors.Is(e, denied) {
		t.Fatal(e)
	}
	failure = ""
	if s, e := a.change("stop", true); s != "stopped" || e != nil || loaded {
		t.Fatal(s, e)
	}
	if _, e = a.change("disable", true); e != nil {
		t.Fatal(e)
	}
	if _, e = a.change("start", true); e == nil {
		t.Fatal("ignored registration change")
	}
	a.control = func(...string) (string, error) { return "path = /another", nil }
	if _, e = a.loaded(); e == nil || !strings.Contains(e.Error(), "different launch agent") {
		t.Fatal(e)
	}
}
func TestMissingProfileDaemonLogs(t *testing.T) {
	h := t.TempDir()
	if e := os.Mkdir(LogPath(h, "err"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := Run(t.Context(), h); e == nil {
		t.Fatal("accepted directory as log")
	}
	if _, e := os.Stat(LogPath(h, "out")); e != nil {
		t.Fatal(e)
	}
}

func TestAutostartRegistrationDoesNotWaitForWorker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := t.TempDir()
	a, err := newAgent(agentLabel(h), "/tmp/ysync", h)
	if err != nil {
		t.Fatal(err)
	}
	missing := exec.Command("/bin/sh", "-c", "exit 113").Run()
	a.control = func(args ...string) (string, error) {
		switch args[0] {
		case "print":
			return "", missing
		case "enable", "bootstrap":
			return "", nil
		}
		t.Fatalf("unexpected command %v", args)
		return "", nil
	}
	start := time.Now()
	if _, e := a.change("enable", false); e != nil {
		t.Fatal(e)
	}
	if time.Since(start) > time.Second {
		t.Fatal("waited for daemon")
	}
	if ok, e := autostartFile(a.path, a.content, "status"); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if _, e := os.Stat(filepath.Join(h, "daemon.ready")); !os.IsNotExist(e) {
		t.Fatal("false readiness", e)
	}
}
