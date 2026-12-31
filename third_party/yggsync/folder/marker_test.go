//go:build darwin || linux

package folder

import (
	"crypto/rand"
	"errors"
	"github.com/svanichkin/yggsync"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeMarker(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	profile, dir := t.TempDir(), t.TempDir()
	n, err := yggsync.Open(yggsync.Config{Dir: profile, Address: "200::1"})
	check(err)
	defer n.Close()
	expected := rand.Text()
	// Simulate an already connected folder and its profile.
	known := filepath.Join(profile, "folder", short("docs"))
	marker := filepath.Join(dir, idFile)
	check(os.MkdirAll(filepath.Dir(known), 0700))
	check(os.MkdirAll(filepath.Dir(marker), 0700))
	check(os.WriteFile(known, []byte(expected), 0600))
	check(os.WriteFile(marker, []byte(expected), 0600))
	f, err := Share(n, "docs", dir, Options{})
	check(err)
	if !f.nativeID {
		f.Close()
		t.Skip("no native attributes")
	}
	check(f.Close())
	if _, err := os.Stat(filepath.Join(dir, service)); !os.IsNotExist(err) {
		t.Fatalf("service directory left behind: %v", err)
	}
	got, err := LocalID(dir)
	check(err)
	if got != expected {
		t.Fatal("identity changed")
	}
	duplicate := t.TempDir()
	check(unix.Setxattr(duplicate, markerName, []byte(expected), 0))
	if other, err := Share(n, "other", duplicate, Options{}); !errors.Is(err, yggsync.ErrInUse) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("duplicate accepted: %v", err)
	}
	check(unix.Removexattr(dir, markerName))
	check(os.MkdirAll(filepath.Dir(marker), 0700))
	check(os.WriteFile(marker, []byte(expected), 0600))
	f, err = Share(n, "docs", dir, Options{})
	check(err)
	defer f.Close()
	if !f.Waiting() || !errors.Is(f.Scan(t.Context()), yggsync.ErrAway) {
		t.Fatal("stale marker unpaused folder")
	}
	check(unix.Setxattr(dir, markerName, []byte(expected), 0))
	check(f.Scan(t.Context()))
	if f.Waiting() {
		t.Fatal("folder did not resume")
	}
	check(unix.Removexattr(dir, markerName))
	if !errors.Is(f.Scan(t.Context()), yggsync.ErrAway) {
		t.Fatal("ignored live xattr loss")
	}
}

func TestLocalMarkerExcluded(t *testing.T) {
	dir := t.TempDir()
	file, err := os.CreateTemp(dir, "file")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := unix.Fsetxattr(int(file.Fd()), markerName, []byte(rand.Text()), 0); err != nil {
		if errors.Is(err, unix.ENOTSUP) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	all, err := readAttrs(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := all[xattrPrefix+markerName]; ok {
		t.Fatal("marker leaked")
	}
	attrs, err := decode(encode(map[string][]byte{"mac:user.ysync.id": {}, "linux:user.ysync.id": {}, "win:USER.YSYNC.ID": {}, "linux:user.keep": {1}}))
	if err != nil || len(attrs) != 1 || attrs["linux:user.keep"] == nil {
		t.Fatal(attrs, err)
	}
}
