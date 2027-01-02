package daemon

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestDaemonOwnership(t *testing.T) {
	home := t.TempDir()
	f, err := Lock(home)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if other, err := Lock(home); !errors.Is(err, profile.ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("second lock: %v", err)
	}
	if active, err := running(home); err != nil || !active {
		t.Fatalf("locked: %v %v", active, err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if active, err := running(home); err != nil || active {
		t.Fatalf("released: %v %v", active, err)
	}
}
func TestLoginEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a b", "entry")
	for i, a := range []string{"status", "enable", "enable", "status", "disable", "disable"} {
		enabled, err := autostartFile(path, "expected", a)
		if err != nil || enabled != (i >= 1 && i <= 3) {
			t.Fatalf("%s %v %v", a, enabled, err)
		}
	}
	if err := os.WriteFile(path, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"enable", "disable"} {
		if _, err := autostartFile(path, "expected", a); err == nil {
			t.Fatal(a)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "custom" {
			t.Fatal("changed custom entry")
		}
	}
}

func TestDaemonOnlineBeforeSetup(t *testing.T) {
	home := t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	uri := "tcp://" + ln.Addr().String()
	ln.Close()
	if err := engine.Execute(ctx, home, []string{"listen", "add", uri}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- runDaemon(ctx, home, log.New(io.Discard, "", 0)) }()
	for ReadDiagnostics(home, true) == nil || waitingForSetup(home) {
		select {
		case err := <-done:
			t.Fatalf("early exit: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if state, err := Control(home, "status"); err != nil || state != "running" {
		t.Fatal(state, err)
	}
	if err := engine.Execute(ctx, home, []string{"share", "vault", t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if state, err := Control(home, "stop"); err != nil || state != "stopped" {
		t.Fatal(state, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if waitingForSetup(home) {
		t.Fatal("stale readiness")
	}
}

func TestProfileLog(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "ysync.err")
	if err := os.WriteFile(target, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openLog(home, "err")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(" second"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(LogPath(home, "err")); err != nil || string(b) != "first second" {
		t.Fatal(err, string(b))
	}
}
