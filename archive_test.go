package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArchiveActions(t *testing.T) {
	home := t.TempDir()
	dir, err := canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := initHome(home); err != nil {
		t.Fatal(err)
	}
	if err := execute(t.Context(), home, []string{"share", "docs", dir}); err != nil {
		t.Fatal(err)
	}
	write := func(p string) string {
		path := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old := ".yggsync/old/" + time.Now().UTC().Format("2006-01-02 15-04-05") + " deleted/"
	write(old + "one")
	write(old + "two")
	part := write(".yggsync/tmp/" + strings.Repeat("a", 24) + "-" + strings.Repeat("b", 64))
	keep := write(".yggsync/tmp/other")
	do := func(act archiveAction) *archive {
		a, err := manageArchive(t.Context(), home, "docs", dir, act)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := do(archiveAction{})
	if len(a.versions) != 2 || len(a.parts) != 1 {
		t.Fatal(a)
	}
	m := classic{stack: []*column{{items: []entry{{key: "archive"}}}}}
	m.showArchive(a)
	m.open()
	m.open()
	if m.armed == nil || m.busy {
		t.Fatal("restore without confirmation")
	}
	m.move(1)
	m.open()
	if m.armed == nil || m.busy {
		t.Fatal("delete without confirmation")
	}
	restored := filepath.Join(dir, a.versions[0].old.Path)
	a = do(archiveAction{"restore", a.versions[:1]})
	stale := a.versions[:1]
	a = do(archiveAction{"delete", stale})
	if len(a.versions) != 1 {
		t.Fatal(a)
	}
	if _, err := manageArchive(t.Context(), home, "docs", dir, archiveAction{"delete", stale}); err == nil {
		t.Fatal("accepted stale list")
	}
	a = do(archiveAction{"delete", a.versions})
	if len(a.versions) != 0 || len(a.parts) != 1 {
		t.Fatal(a)
	}
	a = do(archiveAction{"parts", a.parts})
	if _, err := os.Stat(part); !os.IsNotExist(err) || len(a.parts) != 0 {
		t.Fatal("partial remains")
	}
	for _, p := range []string{restored, keep} {
		if b, err := os.ReadFile(p); err != nil || string(b) != "original" {
			t.Fatal(p, err)
		}
	}
}
