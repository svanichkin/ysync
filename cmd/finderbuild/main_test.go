//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundleBuild(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, name := range []string{"codesign", "xcrun"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho \"$@\" >> commands\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	for _, cert := range []string{"", "Test Certificate"} {
		t.Setenv("YSYNC_SIGN_IDENTITY", cert)
		main()
		root := "bin/Ysync Finder.app"
		for path, want := range map[string]string{root: "YsyncFinder", root + "/Contents/PlugIns/Badges.appex": "com.apple.FinderSync"} {
			b, err := os.ReadFile(path + "/Contents/Info.plist")
			if err != nil || !strings.Contains(string(b), "<string>"+want+"</string>") {
				t.Fatal(path, err)
			}
		}
		if cert == "" {
			cert = "-"
		}
		b, err := os.ReadFile("commands")
		log := string(b)
		if err != nil || strings.Count(log, "--sign "+cert+" ") != 3 || strings.Count(log, "swiftc ") != 3 || !strings.HasSuffix(log, "--verify --deep --strict "+root+"\n") {
			t.Fatal(log, err)
		}
		if err = os.Remove("commands"); err != nil {
			t.Fatal(err)
		}
	}
}
