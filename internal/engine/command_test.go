package engine

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/svanichkin/ysync/internal/profile"
)

func TestConfig(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	run := func(a ...string) error { return Execute(t.Context(), home, a) }
	if e := run("init"); e != nil {
		t.Fatal(e)
	}
	if run("init") == nil {
		t.Fatal("reinitialized identity")
	}
	if run("share", "secrets", home) == nil {
		t.Fatal("shared identity")
	}
	if e := run("share", "vault", root, "media/**"); e != nil {
		t.Fatal(e)
	}
	if run("share", "again", root) == nil {
		t.Fatal("overlap")
	}
	if run("policy", "vault", "bogus") == nil {
		t.Fatal("invalid policy")
	}
	c, e := profile.Load(home)
	if e != nil || c.Shares["vault"].Policy != "auto" {
		t.Fatal(c, e)
	}
	if e = run("only", "vault", "documents"); e != nil {
		t.Fatal(e)
	}
	c, e = profile.Load(home)
	if e != nil || !c.Shares["vault"].Skip("media", true) {
		t.Fatal(c, e)
	}
}

func TestCommandOutput(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	for _, cmd := range []string{"init", "address", "config"} {
		output.Reset()
		if err := Command(t.Context(), home, []string{cmd}, &output); err != nil {
			t.Fatal(err)
		}
		if cmd == "config" {
			if !strings.HasPrefix(output.String(), filepath.Join(home, "config.json")+"\n") {
				t.Fatal(output.String())
			}
			continue
		}
		key, err := profile.ReadKey(home)
		if err != nil {
			t.Fatal(err)
		}
		if output.String() != profile.Address(key)+"\n" {
			t.Fatal(output.String())
		}
	}
}
