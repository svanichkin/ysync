package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFolderConflictList(t *testing.T) {
	m := classic{home: t.TempDir(), ctx: t.Context(), cols: 96}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		root := filepath.Join(base, name)
		pending := filepath.Join(root, ".yggsync", "conflicts", "100-200-12345678")
		if err := os.MkdirAll(pending, 0700); err != nil {
			t.Fatal(err)
		}
		for path, data := range map[string]string{filepath.Join(root, "a b.txt"): "current", filepath.Join(pending, "a b.txt"): "prior"} {
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := execute(m.ctx, m.home, []string{"share", name, root}); err != nil {
			t.Fatal(err)
		}
	}
	m.init()
	for _, label := range []string{"Настройки", "Папки", "alpha"} {
		m.focusChild(label)
	}
	wait := func() {
		t.Helper()
		for m.busy {
			select {
			case r := <-m.done:
				if r.err != nil {
					t.Fatal(r.err)
				}
				m.busy = false
				m.finish(r)
			case <-time.After(5 * time.Second):
				t.Fatal("timeout")
			}
		}
	}
	card := m.top()
	m.move(1)
	if card.current().name != "Конфликты" {
		t.Fatal(card.current())
	}
	m.open()
	wait()
	if m.top().nav != 1 || m.top().current().name != "a b.txt" {
		t.Fatal(m.top().items)
	}
	m.open()
	m.move(1)
	m.open()
	wait()
	if m.top().current().name != "Нет конфликтов" {
		t.Fatal(m.top().items)
	}
	m.back()
	if m.top() != card {
		t.Fatal("wrong parent")
	}
	r := runMenu(m.ctx, m.home, []string{"conflicts"})
	if r.err != nil || !strings.HasPrefix(r.text, "beta ") || strings.Contains(r.text, "alpha ") {
		t.Fatal(r)
	}
}

func TestRootConflictArrow(t *testing.T) {
	m := classic{home: t.TempDir(), ctx: t.Context()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	for _, configured := range []bool{false, true} {
		if configured {
			if err := execute(m.ctx, m.home, []string{"share", "docs", t.TempDir()}); err != nil {
				t.Fatal(err)
			}
		}
		m.init()
		found := false
		for _, e := range m.top().items {
			if e.name == "Конфликты" {
				found = e.rightIcon() == ">" && e.run != nil
			}
		}
		if !found {
			t.Fatalf("missing conflict arrow or action, configured=%v", configured)
		}
	}
}
