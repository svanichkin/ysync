package main

import (
	"github.com/gdamore/tcell/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnshareFromFolderFooter(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	if err := initHome(home); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if err := execute(t.Context(), home, args); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	run("share", "local", dir)
	run("status")
	if err := execute(t.Context(), home, []string{"unshare", "local", "wrong"}); err == nil {
		t.Fatal("stale path accepted")
	}
	m := classic{home: home, ctx: t.Context(), cols: 96}
	m.init()
	m.finish(menuResult{args: []string{"share", "local", dir}})
	m.open()
	c := m.top()
	if len(c.items) != c.nav+3 {
		t.Fatal("footer size")
	}
	for i, want := range []string{"−", "<", "x"} {
		if c.items[c.nav+i].name != want {
			t.Fatal("footer order")
		}
	}
	c.pos = c.nav
	m.open()
	if m.armed == nil || m.armed.confirm != "✓" || m.busy {
		t.Fatal("first press")
	}
	m.move(1)
	m.move(-1)
	if m.armed != nil {
		t.Fatal("selection should cancel")
	}
	m.open()
	m.key(tcell.NewEventKey(tcell.KeyEsc, 0, 0))
	if m.armed != nil || m.busy {
		t.Fatal("escape should cancel")
	}
	m.open()
	m.open()
	if m.busy {
		t.Fatal("unexpected unshare")
	}
	m.open()
	select {
	case result := <-m.done:
		if result.err != nil {
			t.Fatal(result.err)
		}
		m.busy = false
		m.finish(result)
	case <-time.After(4 * time.Second):
		t.Fatal("missing unshare")
	}
	if len(m.stack) != 4 || m.top().current().name != "+" {
		t.Fatal("expected empty list")
	}
	cfg, err := load(home)
	if err != nil || len(cfg.Shares) != 0 {
		t.Fatal("still shared")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatal("local file lost")
	}
	if _, err := os.Stat(filepath.Join(dir, ".yggsync")); err != nil {
		t.Fatal(err)
	}
	run("share", "local", dir)
	run("status")
}
