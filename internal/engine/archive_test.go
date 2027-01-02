package engine

import (
	"github.com/svanichkin/ysync/internal/profile"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPartialTransferConfirmation(t *testing.T) {
	h := t.TempDir()
	dir, e := profile.Canonical(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = profile.InitHome(h); e != nil {
		t.Fatal(e)
	}
	if e = profile.ApplyEdit(t.Context(), h, "share", []string{"docs", dir}); e != nil {
		t.Fatal(e)
	}
	tmp := filepath.Join(dir, ".yggsync", "tmp")
	if e = os.MkdirAll(tmp, 0700); e != nil {
		t.Fatal(e)
	}
	part := filepath.Join(tmp, strings.Repeat("a", 24)+"-"+strings.Repeat("b", 64))
	keep := filepath.Join(tmp, "other")
	write := func(path, s string) {
		if e := os.WriteFile(path, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(keep, "untouched")
	write(part, "start")
	request := func(ok bool, op string, files []SavedFile) *Archive {
		t.Helper()
		a, e := ManageArchive(t.Context(), h, "docs", dir, ArchiveAction{Op: op, Files: files})
		if (e == nil) != ok {
			t.Fatal(op, e)
		}
		return a
	}
	a := request(true, "", nil)
	if len(a.Parts) != 1 {
		t.Fatal(a)
	}
	for _, op := range []string{"restore", "delete", "invalid"} {
		request(false, op, a.Parts)
	}
	request(false, "restore", nil)
	write(part, "more bytes arrived")
	request(false, "parts", a.Parts)
	if b, e := os.ReadFile(part); e != nil || string(b) != "more bytes arrived" {
		t.Fatal(string(b), e)
	}
	fresh := request(true, "", nil)
	if len(request(true, "parts", fresh.Parts).Parts) != 0 {
		t.Fatal("still present")
	}
	if _, e := os.Stat(part); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(keep); e != nil || string(b) != "untouched" {
		t.Fatal(e)
	}
}
