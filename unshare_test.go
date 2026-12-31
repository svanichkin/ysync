package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/svanichkin/yggsync/folder"
)

func TestUnshareKeepsFiles(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	if err := initHome(home); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if err := execute(t.Context(), home, args); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	run("share", "local", dir)
	run("status")
	before, err := folder.LocalID(dir)
	if err != nil || before == "" {
		t.Fatal(before, err)
	}
	if err := execute(t.Context(), home, []string{"unshare", "local", "wrong"}); err == nil {
		t.Fatal("stale path accepted")
	}
	run("unshare", "local")
	cfg, err := load(home)
	if err != nil || len(cfg.Shares) != 0 {
		t.Fatal("still shared")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatal("local file lost")
	}
	if after, err := folder.LocalID(dir); err != nil || after != before {
		t.Fatal("unshare lost the marker", err)
	}
	run("share", "local", dir)
	run("status")
	if after, err := folder.LocalID(dir); err != nil || after != before {
		t.Fatal("reconnecting changed the marker", err)
	}
}
