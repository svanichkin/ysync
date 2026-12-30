package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestExclusionMenu(t *testing.T) {
	m := classic{ctx: t.Context(), home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "9p2000")
	file := filepath.Join(root, "notes", ".test file")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := execute(m.ctx, m.home, []string{"share", "remote", root, "notes"}); err != nil {
		t.Fatal(err)
	}
	realRoot, err := canonical(root)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(t.TempDir(), filepath.Join(root, "notes", "outside")); err != nil {
			t.Fatal(err)
		}
	}
	addr := linkTestDevice(t, m.home)
	if err := execute(m.ctx, m.home, []string{"device", "allow", addr, "remote"}); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.focusChild("Настройки")
	if m.top().nav != 3 || m.top().items[0].key != "daemon" || m.top().items[2].name != "Конфликты" || m.top().items[1].key != "peers" {
		t.Fatal(m.top().items)
	}
	m.back()
	pick := func(label string) {
		t.Helper()
		for i, e := range m.top().items {
			if e.name == label {
				m.top().pos = i
				m.open()
				return
			}
		}
		t.Fatal("missing", label)
	}
	checkAt := func(depth int, excluded ...string) {
		t.Helper()
		select {
		case r := <-m.done:
			if r.err != nil {
				t.Fatal(r.err)
			}
			m.busy = false
			m.finish(r)
		case <-time.After(3 * time.Second):
			t.Fatal("save timeout")
		}
		cfg, err := load(m.home)
		if err != nil {
			t.Fatal(err)
		}
		s := cfg.Shares["remote"]
		if !slices.Equal(s.Include, []string{"notes"}) || len(s.Exclude) != 0 || !slices.Equal(s.PeerExclude[addr], excluded) || len(m.stack) != depth || s.skip("notes/.test file", false) {
			t.Fatal(s, len(m.stack))
		}
	}
	pick("Устройства")
	pick("Ноутбук")
	pick("Синхронизация")
	pick("Основное")
	pick("9p2000")
	pick("Исключить")
	for _, tc := range []struct{ choice, path string }{{".test file", "notes/.test file"}, {"✓", "notes"}} {
		pick("+")
		pick("notes")
		for _, e := range m.top().items {
			if e.name == "outside" || e.name == ".." {
				t.Fatal("external navigation", e.name)
			}
		}
		pick(tc.choice)
		checkAt(7, tc.path)
		if m.top().current().name != tc.path {
			t.Fatal("focus")
		}
		pick(tc.path)
		card := m.top()
		if card.nav != 1 || card.current().name != filepath.Join(realRoot, tc.path) || card.current().rightIcon() != ">" {
			t.Fatal("missing editable path")
		}
		m.open()
		if m.top().nav != 1 || m.top().items[0].name != "notes" {
			t.Fatal("expected picker rooted at share")
		}
		pick("<")
		if m.top() != card || m.busy {
			t.Fatal("cancel changed exclusion")
		}
		m.open()
		pick("notes")
		next := "notes"
		if tc.choice == "✓" {
			pick(".test file")
			next = "notes/.test file"
		} else {
			pick("✓")
		}
		checkAt(8, next)
		if m.top().current().name != filepath.Join(realRoot, next) {
			t.Fatal("wrong path after replacement")
		}
		pick("−")
		if m.armed == nil || m.armed.confirm != "Снять исключение?" || m.busy {
			t.Fatal("missing confirmation")
		}
		m.open()
		checkAt(7)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatal("file changed", err)
	}
}
