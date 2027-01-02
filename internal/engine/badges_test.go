package engine

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/profile"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

// A partial pull installs the first file without acknowledging the batch.
func TestFinderPartialCopy(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	open := func(exclude map[string]map[string][]string) (*y.Node, *folder.Folder, string) {
		h, root := t.TempDir(), t.TempDir()
		if err := profile.InitHome(h); err != nil {
			t.Fatal(err)
		}
		k, err := profile.ReadKey(h)
		if err != nil {
			t.Fatal(err)
		}
		n, err := y.Open(y.Config{Dir: filepath.Join(h, "state"), Address: profile.Address(k), Key: k, Exclude: exclude})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { n.Close() })
		f, err := folder.Share(n, "samples", root, folder.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return n, f, root
	}
	a, fa, root := open(nil)
	b, fb, dest := open(map[string]map[string][]string{"samples": {a.Address(): {"pending.wav"}}})
	for n, p := range map[*y.Node]*y.Node{a: b, b: a} {
		if err := n.Add(p.Address()); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	first := filepath.Join(root, "android.wav")
	other := filepath.Join(root, "pending.wav")
	write(first, "original")
	write(other, "later")
	for _, f := range []*folder.Folder{fa, fb} {
		if err := f.Scan(ctx); err != nil {
			t.Fatal(err)
		}
	}
	l, r := net.Pipe()
	left := a.Connect(ctx, l, b.Address())
	defer left.Close()
	right := b.Connect(ctx, r, a.Address())
	defer right.Close()
	if err := right.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "android.wav")); err != nil || string(data) != "original" {
		t.Fatal(err, string(data))
	}
	views := inventories{}
	check := func(want string) {
		t.Helper()
		s, err := views.snapshot(ctx, profile.Config{Shares: map[string]profile.Share{"samples": {Path: root}}}, a, map[string]*folder.Folder{"samples": fa})
		if err != nil || s.Files[first] != want || s.Files[other] != "local" {
			t.Fatalf("%v %v", s.Files, err)
		}
		if len(a.Copies("samples", "android.wav")) != 0 {
			t.Fatal("unexpected batch acknowledgement")
		}
	}
	check("copy")
	check("copy")
	write(first, "edited version")
	if err := fa.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	check("local")
	if err := right.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	check("copy")
	if err := os.Remove(filepath.Join(dest, "android.wav")); err != nil {
		t.Fatal(err)
	}
	if err := fb.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	check("local")
}
