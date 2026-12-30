package main

import (
	"os"
	"path/filepath"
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
	m.init()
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
	check := func(excluded ...string) {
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
		if !slices.Equal(s.Include, []string{"notes"}) || !slices.Equal(s.Exclude, excluded) || len(m.stack) != 5 || s.skip("notes/.test file", false) != (len(excluded) > 0) {
			t.Fatal(s, len(m.stack))
		}
	}
	pick("Настройки")
	pick("Профиль")
	pick("Исключить")
	pick("9p2000")
	for _, tc := range []struct{ choice, path string }{{".test file", "notes/.test file"}, {"✓", "notes"}} {
		pick("+")
		pick("notes")
		pick(tc.choice)
		check(tc.path)
		if m.top().current().name != tc.path {
			t.Fatal("focus")
		}
		pick(tc.path)
		pick("−")
		m.open()
		check()
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatal("file changed", err)
	}
}
