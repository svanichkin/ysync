package main

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCLIProfile(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "profile")
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	call := func(ok bool, a ...string) {
		t.Helper()
		if err := runCLI(t.Context(), home, a); (err == nil) != ok {
			t.Fatal(a, err)
		}
	}
	call(true)
	call(true, "help")
	if runCLI(t.Context(), "", []string{"init"}) == nil {
		t.Fatal("empty profile")
	}
	call(false, "autostart", "enable")
	call(true, "init")
	call(true, "daemon", "status")
	call(false, "daemon", "bogus")
	call(false, "autostart", "bogus")
	call(false, "service", "bogus")
	call(false, "finder", "bogus")
	if runtime.GOOS == "darwin" {
		call(true, "autostart", "status")
		call(true, "finder", "status")
	}
	call(true, "share", "notes", t.TempDir())
	call(false, "share", "notes", t.TempDir())
}
func TestMainInit(t *testing.T) {
	old, flags := os.Args, flag.CommandLine
	defer func() { os.Args = old; flag.CommandLine = flags }()
	home := t.TempDir()
	t.Setenv("YSYNC_HOME", home)
	os.Args = []string{"ysync", "init"}
	flag.CommandLine = flag.NewFlagSet("ysync", flag.ContinueOnError)
	main()
	if _, err := os.Stat(filepath.Join(home, "identity")); err != nil {
		t.Fatal(err)
	}
}
