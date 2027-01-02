package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/svanichkin/yggsync/folder"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestRuleConfig(t *testing.T) {
	home := t.TempDir()
	run := func(a ...string) {
		t.Helper()
		if err := Execute(t.Context(), home, a); err != nil {
			t.Fatal(a, err)
		}
	}
	run("init")
	run("share", "vault", t.TempDir())
	run("share", "photos", t.TempDir())
	check := func(name, key string, want folder.Conflict, merge bool) {
		t.Helper()
		c, e := profile.Load(home)
		if e != nil {
			t.Fatal(e)
		}
		o, e := c.Shares[name].Options(time.Second, c.Rules, nil)
		if e != nil {
			t.Fatal(e)
		}
		if o.Rule(key) != want || o.Text(key) != merge {
			t.Fatal(name, key, o.Rule(key), o.Text(key))
		}
	}
	check("vault", "pic.HeIc", folder.KeepBoth, false)
	check("vault", "doc.PDF", folder.Ask, false)
	check("vault", "x.md", folder.Ask, true)
	run("rule", "@", "*.MD", "both")
	check("vault", "x.md", folder.KeepBoth, false)
	run("rule", "vault", "text", "newest")
	check("vault", "x.md", folder.Newest, false)
	check("photos", "x.md", folder.KeepBoth, false)
	run("rule", "vault", "*.md", "external:slow")
	check("vault", "x.md", folder.Ask, false)
	run("rule", "vault", "*.md", "reset")
	check("vault", "x.md", folder.Newest, false)
	run("policy", "vault", "auto")
	check("vault", "x.md", folder.KeepBoth, false)
	for _, args := range [][]string{{"rule", "vault", "*", "both"}, {"rule", "@", "text", "bad"}, {"rule", "absent", "image", "ask"}} {
		if Execute(t.Context(), home, args) == nil {
			t.Fatal(args)
		}
	}
	check("vault", "x.md", folder.KeepBoth, false)
}

func TestExternalProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	helper := write("slow helper", "#!/bin/sh\nsleep 0.1\ncat \"$1\" \"$2\" > \"$3\"\necho change > \"$1\"\n")
	t.Setenv("YSYNC_RESOLVER_SLOW", helper)
	now := write("now.md", "A")
	before := write("old.md", "B")
	r := resolverHandlers(ResolverPrograms(), dir)["external:slow"]
	if r == nil {
		t.Fatal("no handler")
	}
	result, e := r(t.Context(), now, before)
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(result)
	for p, want := range map[string]string{result: "AB", now: "A", before: "B"} {
		if b, e := os.ReadFile(p); e != nil || string(b) != want {
			t.Fatal(p, e)
		}
	}
	fail := write("fail", "#!/bin/sh\nexit 1\n")
	if _, e := runResolver(t.Context(), dir, fail, now, before); e == nil {
		t.Fatal("ignored failure")
	}
}
