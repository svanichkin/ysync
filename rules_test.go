package main

import (
	"github.com/svanichkin/yggsync/folder"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRuleConfig(t *testing.T) {
	home := t.TempDir()
	run := func(a ...string) {
		t.Helper()
		if err := execute(t.Context(), home, a); err != nil {
			t.Fatal(a, err)
		}
	}
	run("init")
	run("share", "vault", t.TempDir())
	run("share", "photos", t.TempDir())
	check := func(name, key string, want folder.Conflict, merge bool) {
		t.Helper()
		c, e := load(home)
		if e != nil {
			t.Fatal(e)
		}
		o, e := c.Shares[name].options(time.Second, c.Rules, nil)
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
		if execute(t.Context(), home, args) == nil {
			t.Fatal(args)
		}
	}
	check("vault", "x.md", folder.KeepBoth, false)
}

func TestExtensionFromMenu(t *testing.T) {
	m := classic{ctx: t.Context(), home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	pick := func(label string) {
		t.Helper()
		for i, e := range m.top().items {
			if e.name == label {
				m.top().pos = i
				m.open()
				return
			}
		}
		t.Fatal("missing", label)
	}
	pick("Настройки")
	pick("Конфликты")
	pick("+")
	*m.top().current().field = "*.PSD"
	pick("Спрашивать")
	select {
	case r := <-m.done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		m.busy = false
		m.finish(r)
	case <-time.After(3 * time.Second):
		t.Fatal("not saved")
	}
	if m.top().current().name != "*.psd" {
		t.Fatal(m.top().current().name)
	}
	m.open()
	if m.top().current().mark != "✓" || m.top().current().name != "Спрашивать" {
		t.Fatal("choice")
	}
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
	r := resolverHandlers(resolverPrograms(), dir)["external:slow"]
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

func TestConflictMenuFooter(t *testing.T) {
	m := classic{home: t.TempDir(), ctx: t.Context()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := execute(m.ctx, m.home, []string{"share", "notes", dir}); err != nil {
		t.Fatal(err)
	}
	for _, path := range [][]string{{"Настройки", "Конфликты"}, {"Настройки", "Профиль", "Папки", filepath.Base(dir), "Конфликты", "Свои правила"}} {
		m.init()
		for _, label := range path {
			c := m.top()
			for i, e := range c.items {
				if e.name == label {
					c.pos = i
					break
				}
			}
			if c.current().name != label {
				t.Fatalf("missing %s", label)
			}
			m.open()
		}
		c := m.top()
		for i, e := range c.items {
			if i < c.nav && (e.name == "+" || e.name == "<" || e.name == "x") {
				t.Errorf("%v: unexpected %q above divider", path, e.name)
			}
		}
		if len(c.items) != c.nav+3 || c.items[c.nav].name != "+" || c.items[c.nav+1].name != "<" || c.items[c.nav+2].name != "x" {
			t.Errorf("%v: expected + < x below divider", path)
		}
	}
}
