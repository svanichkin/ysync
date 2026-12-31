package folder

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/yggsync"
)

func TestResumeAndCleanup(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	n, err := yggsync.Open(yggsync.Config{Dir: t.TempDir(), Address: "200::1"})
	check(err)
	defer n.Close()
	root := t.TempDir()
	f, err := Share(n, "docs", root, Options{})
	check(err)
	defer f.Close()
	c := content{f}
	open := func() yggsync.Staged {
		s, err := c.Stage(yggsync.Item{Key: "test.bin", Size: 2 << 20}, strings.Repeat("a", 64), "")
		check(err)
		return s
	}
	done := func(start time.Time) { c.DownloadsComplete("b", start, []string{"b"}) }
	s := open()
	data := []byte("downloaded block")
	_, err = s.WriteAt(data, 0)
	check(err)
	started := time.Now()
	check(s.Close())
	done(started)
	s = open()
	f.clean()
	done(time.Now())
	got := make([]byte, len(data))
	_, err = s.ReadAt(got, 0)
	check(err)
	if !bytes.Equal(got, data) {
		t.Fatal("lost resumable block")
	}
	check(s.Close())
	dir := filepath.Join(root, tmpDir)
	entries, err := os.ReadDir(dir)
	check(err)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	p := filepath.Join(dir, entries[0].Name())
	check(os.WriteFile(p, []byte("other content"), 0600))
	done(time.Now())
	b, err := os.ReadFile(p)
	check(err)
	if string(b) != "other content" {
		t.Fatal("stale cleanup removed a replacement")
	}
	f.clean()
	done(time.Now())
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("empty temporary directory left: %v", err)
	}
}
