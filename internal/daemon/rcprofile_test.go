package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRCLogin(t *testing.T) {
	lib := t.TempDir()
	profile := filepath.Join(lib, "profile")
	if e := os.WriteFile(profile, []byte("echo init"), 0600); e != nil {
		t.Fatal(e)
	}
	entry := func(action string, want bool) {
		t.Helper()
		if ok, e := rcAutostart(lib, "ysync-one", "/bin/ysync", "/usr/a'b", action); ok != want || e != nil {
			t.Fatal(action, ok, e)
		}
	}
	entry("status", false)
	entry("enable", true)
	entry("enable", true)
	b, e := os.ReadFile(filepath.Join(lib, "ysync", "ysync-one.rc"))
	if e != nil || !strings.Contains(string(b), "'/usr/a''b'") {
		t.Fatal(string(b), e)
	}
	entry("status", true)
	entry("disable", false)
	entry("status", false)
	s, e := os.ReadFile(profile)
	if e != nil || string(s) != "echo init\n"+rcHook+"\n" {
		t.Fatal(string(s), e)
	}
}
