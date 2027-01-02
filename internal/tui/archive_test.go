package tui

import (
	"bytes"
	"context"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"

	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

func TestArchiveActions(t *testing.T) {
	home, err := profile.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir, err := profile.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	if err := engine.Execute(t.Context(), home, []string{"share", "docs", dir}); err != nil {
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
	legacy := write(".yggsync/old/untouched")
	write("one")
	write("two")
	archiveExchange(t, home, dir, func(dest string) {
		for _, name := range []string{"one", "two"} {
			if err := os.Remove(filepath.Join(dest, name)); err != nil {
				t.Fatal(err)
			}
		}
	})
	part := write(".yggsync/tmp/" + strings.Repeat("a", 24) + "-" + strings.Repeat("b", 64))
	keep := write(".yggsync/tmp/other")
	do := func(act engine.ArchiveAction) *engine.Archive {
		a, err := engine.ManageArchive(t.Context(), home, "docs", dir, act)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := do(engine.ArchiveAction{})
	if len(a.Versions) != 2 || len(a.Parts) != 1 {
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
	restored := filepath.Join(dir, a.Versions[0].Old.Path)
	a = do(engine.ArchiveAction{Op: "restore", Files: a.Versions[:1]})
	stale := a.Versions[:1]
	a = do(engine.ArchiveAction{Op: "delete", Files: stale})
	if len(a.Versions) != 1 {
		t.Fatal(a)
	}
	if _, err := engine.ManageArchive(t.Context(), home, "docs", dir, engine.ArchiveAction{Op: "delete", Files: stale}); err == nil {
		t.Fatal("accepted stale list")
	}
	a = do(engine.ArchiveAction{Op: "delete", Files: a.Versions})
	if len(a.Versions) != 0 || len(a.Parts) != 1 {
		t.Fatal(a)
	}
	a = do(engine.ArchiveAction{Op: "parts", Files: a.Parts})
	if _, err := os.Stat(part); !os.IsNotExist(err) || len(a.Parts) != 0 {
		t.Fatal("partial remains")
	}
	for _, p := range []string{restored, keep, legacy} {
		if b, err := os.ReadFile(p); err != nil || string(b) != "original" {
			t.Fatal(p, err)
		}
	}
}

func archiveExchange(t *testing.T, home, dir string, edit func(string)) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func(h, path string) (*y.Node, *folder.Folder) {
		k, err := profile.ReadKey(h)
		check(err)
		n, err := y.Open(y.Config{Dir: filepath.Join(h, "state"), Address: profile.Address(k), Key: k})
		check(err)
		f, err := folder.Share(n, "docs", path, folder.Options{})
		check(err)
		return n, f
	}
	other, dest := t.TempDir(), t.TempDir()
	check(profile.InitHome(other))
	a, fa := open(home, dir)
	defer a.Close()
	defer fa.Close()
	b, fb := open(other, dest)
	defer b.Close()
	defer fb.Close()
	check(a.Add(b.Address()))
	check(b.Add(a.Address()))
	check(fa.Scan(ctx))
	check(fb.Scan(ctx))
	l, r := net.Pipe()
	left := a.Connect(ctx, l, b.Address())
	defer left.Close()
	right := b.Connect(ctx, r, a.Address())
	defer right.Close()
	check(right.Pull(ctx))
	edit(dest)
	check(fb.Scan(ctx))
	check(left.Pull(ctx))
}

func TestEncryptedArchive(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	home, err := profile.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir, err := profile.Canonical(t.TempDir())
	check(err)
	check(profile.InitHome(home))
	check(engine.Execute(t.Context(), home, []string{"share", "docs", dir}))
	const name = "private-record.bin"
	live := filepath.Join(dir, name)
	before := bytes.Repeat([]byte("confidential-record"), 16000)
	check(os.WriteFile(live, before, 0600))
	archiveExchange(t, home, dir, func(dest string) { check(os.WriteFile(filepath.Join(dest, name), []byte("changed"), 0600)) })
	for _, item := range []string{"old", "state", "closing"} {
		if _, err := os.Stat(filepath.Join(dir, ".yggsync", item)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s: %v", item, err)
		}
	}
	files, err := filepath.Glob(filepath.Join(home, "state", "metadata", "v1", "*", "state"))
	check(err)
	if len(files) != 1 {
		t.Fatal(files)
	}
	list := func() *engine.Archive {
		a, err := engine.ManageArchive(t.Context(), home, "docs", dir, engine.ArchiveAction{})
		check(err)
		return a
	}
	a := list()
	if len(a.Versions) != 1 {
		t.Fatal(a)
	}
	obj := a.Versions[0].Old.File
	if !strings.HasPrefix(obj, filepath.Join(home, "state", "archive")+string(os.PathSeparator)) {
		t.Fatal(obj)
	}
	raw, err := os.ReadFile(obj)
	check(err)
	if bytes.Contains(raw, []byte(name)) || bytes.Contains(raw, before[:40]) {
		t.Fatal("plaintext archive")
	}
	restore := func() error {
		_, err := engine.ManageArchive(t.Context(), home, "docs", dir, engine.ArchiveAction{Op: "restore", Files: list().Versions})
		return err
	}
	raw[len(raw)-1] ^= 1
	check(os.WriteFile(obj, raw, 0600))
	if restore() == nil {
		t.Fatal("restored damaged object")
	}
	got, err := os.ReadFile(live)
	check(err)
	if string(got) != "changed" {
		t.Fatal("live data changed")
	}
	raw[len(raw)-1] ^= 1
	check(os.WriteFile(obj, raw, 0600))
	check(restore())
	got, err = os.ReadFile(live)
	check(err)
	if !bytes.Equal(got, before) {
		t.Fatal("bad restore")
	}
	if len(list().Versions) != 2 {
		t.Fatal("restore lost previous version")
	}

	state, err := os.ReadFile(files[0])
	check(err)
	if len(state) == 0 || bytes.Contains(state, []byte(name)) {
		t.Fatal("missing or exposed metadata")
	}
	state[len(state)-1] ^= 1
	check(os.WriteFile(files[0], state, 0600))
	if _, err := engine.ManageArchive(t.Context(), home, "docs", dir, engine.ArchiveAction{}); err == nil {
		t.Fatal("accepted damaged metadata")
	}
	got, err = os.ReadFile(live)
	check(err)
	if !bytes.Equal(got, before) {
		t.Fatal("damaged metadata affected live file")
	}
}
