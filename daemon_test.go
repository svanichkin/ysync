package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDaemonOwnership(t *testing.T) {
	home := t.TempDir()
	f, err := daemonLock(home)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if other, err := daemonLock(home); !errors.Is(err, errBusy) {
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

func TestDaemonWaitsForSetup(t *testing.T) {
	home := t.TempDir()
	if err := initHome(home); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runDaemon(ctx, home, log.New(io.Discard, "", 0)) }()
	for !waitingForSetup(home) {
		select {
		case err := <-done:
			t.Fatalf("early exit: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if state, err := control(home, "status"); err != nil || state != "waiting" {
		t.Fatal(state, err)
	}
	if err := execute(ctx, home, []string{"listen", "add", "tcp://127.0.0.1:9200"}); err != nil {
		t.Fatal(err)
	}
	if err := execute(ctx, home, []string{"share", "vault", t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if state, err := control(home, "stop"); err != nil || state != "stopped" {
		t.Fatal(state, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if waitingForSetup(home) {
		t.Fatal("stale readiness")
	}
}
