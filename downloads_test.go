package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

func TestDownloadCleanupThreeDevices(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	root := t.TempDir()
	tmp := filepath.Join(root, ".yggsync", "tmp")
	check(os.MkdirAll(tmp, 0700))
	part := func(path string) string {
		h := sha256.Sum256([]byte(path))
		p := filepath.Join(tmp, fmt.Sprintf("%x-", h[:12])+strings.Repeat("b", 64))
		check(os.WriteFile(p, []byte("partial"), 0600))
		past := time.Now().Add(-10 * 24 * time.Hour)
		check(os.Chtimes(p, past, past))
		return p
	}
	stale := part("gone.bin")
	older := part("new.bin")
	preserved := func(p string) {
		t.Helper()
		data, err := os.ReadFile(p)
		check(err)
		if string(data) != "partial" {
			t.Fatal(p)
		}
	}
	absent := func(p string) {
		t.Helper()
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s should be absent: %v", p, err)
		}
	}
	open := func(dir string) (*y.Node, *folder.Folder) {
		h := t.TempDir()
		check(initHome(h))
		k, err := readKey(h)
		check(err)
		n, err := y.Open(y.Config{Dir: filepath.Join(h, "state"), Address: address(k), Key: k})
		check(err)
		t.Cleanup(func() { n.Close() })
		f, err := folder.Share(n, "docs", dir, folder.Options{})
		check(err)
		t.Cleanup(func() { f.Close() })
		return n, f
	}
	a, fa := open(root)
	bRoot := t.TempDir()
	b, fb := open(bRoot)
	c, _ := open(t.TempDir())
	for _, n := range []*y.Node{b, c} {
		check(a.Add(n.Address()))
		check(n.Add(a.Address()))
	}
	connect := func(n *y.Node) *y.Session {
		l, r := net.Pipe()
		left := a.Connect(ctx, l, n.Address())
		right := n.Connect(ctx, r, a.Address())
		t.Cleanup(func() { left.Close(); right.Close() })
		return left
	}
	preserved(stale)
	preserved(older)
	data := bytes.Repeat([]byte("new version"), 200000)
	check(os.WriteFile(filepath.Join(bRoot, "new.bin"), data, 0600))
	check(fb.Scan(ctx))
	ab := connect(b)
	check(ab.Pull(ctx))
	got, err := os.ReadFile(filepath.Join(root, "new.bin"))
	check(err)
	if !bytes.Equal(got, data) {
		t.Fatal("new content missing")
	}
	absent(older)
	preserved(stale)
	check(ab.Pull(ctx))
	preserved(stale)
	id := filepath.Join(root, ".yggsync", "id")
	saved, err := os.ReadFile(id)
	check(err)
	check(os.Remove(id))
	if err := fa.Scan(ctx); !errors.Is(err, y.ErrAway) {
		t.Fatalf("missing marker: %v", err)
	}
	if !fa.Waiting() {
		t.Fatal("folder did not pause")
	}
	ac := connect(c)
	check(ac.Pull(ctx))
	preserved(stale)
	check(os.WriteFile(id, saved, 0600))
	check(fa.Scan(ctx))
	check(ac.Pull(ctx))
	check(ab.Pull(ctx))
	absent(stale)
	absent(tmp)
	got, err = os.ReadFile(filepath.Join(root, "new.bin"))
	check(err)
	if !bytes.Equal(got, data) {
		t.Fatal("missing marker caused data loss")
	}
}
