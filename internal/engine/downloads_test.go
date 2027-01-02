package engine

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

	"github.com/svanichkin/ysync/internal/profile"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

func TestDownloadCleanupThreeDevices(t *testing.T) {
	testDownloadCleanup(t, 3)
}

func TestDownloadCleanupManyDevices(t *testing.T) {
	for _, count := range []int{5, 10} {
		t.Run(fmt.Sprintf("%d_members", count), func(t *testing.T) { testDownloadCleanup(t, count) })
	}
}

func testDownloadCleanup(t *testing.T, count int) {
	t.Helper()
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
	open := func(dir string, shared map[string][]string) (*y.Node, *folder.Folder) {
		h := t.TempDir()
		check(profile.InitHome(h))
		k, err := profile.ReadKey(h)
		check(err)
		n, err := y.Open(y.Config{Dir: filepath.Join(h, "state"), Address: profile.Address(k), Key: k, Shared: shared})
		check(err)
		t.Cleanup(func() { n.Close() })
		f, err := folder.Share(n, "docs", dir, folder.Options{})
		check(err)
		t.Cleanup(func() { f.Close() })
		return n, f
	}

	bRoot := t.TempDir()
	b, fb := open(bRoot, nil)
	c, _ := open(t.TempDir(), nil)
	peers := []*y.Node{b, c}
	var shared map[string][]string
	if count > 3 {
		for len(peers) < count-1 {
			n, _ := open(t.TempDir(), nil)
			peers = append(peers, n)
		}
		var addresses []string
		for _, n := range peers {
			addresses = append(addresses, n.Address())
		}
		shared = map[string][]string{"docs": addresses, "docs#attrs": addresses}
	}
	a, fa := open(root, shared)
	if shared != nil {
		// Paired devices without access to docs must never hold up cleanup.
		for range 2 {
			other, _ := open(t.TempDir(), nil)
			check(a.Add(other.Address()))
			check(other.Add(a.Address()))
		}
	}
	for _, n := range peers {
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
	// Replace the volume with an empty mount point without its marker.
	saved := filepath.Join(t.TempDir(), "mounted")
	check(os.Rename(root, saved))
	check(os.Mkdir(root, 0700))
	if err := fa.Scan(ctx); !errors.Is(err, y.ErrAway) {
		t.Fatalf("missing marker: %v", err)
	}
	if !fa.Waiting() {
		t.Fatal("folder did not pause")
	}
	ac := connect(c)
	check(ac.Pull(ctx))
	preserved(filepath.Join(saved, ".yggsync", "tmp", filepath.Base(stale)))
	check(os.Remove(root))
	check(os.Rename(saved, root))
	check(fa.Scan(ctx))
	check(ac.Pull(ctx))
	check(ab.Pull(ctx))
	// Repeated passes from a single device cannot stand in for missing peers.
	for i := len(peers) - 1; i >= 2; i-- {
		preserved(stale)
		check(ab.Pull(ctx))
		preserved(stale)
		check(connect(peers[i]).Pull(ctx))
	}
	absent(stale)
	absent(tmp)
	got, err = os.ReadFile(filepath.Join(root, "new.bin"))
	check(err)
	if !bytes.Equal(got, data) {
		t.Fatal("missing marker caused data loss")
	}
}
