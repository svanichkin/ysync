package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeviceFolders(t *testing.T) {
	m := classic{ctx: t.Context(), home: t.TempDir(), cols: 96}
	other := t.TempDir()
	for _, h := range []string{m.home, other} {
		if err := initHome(h); err != nil {
			t.Fatal(err)
		}
	}
	key, err := readKey(other)
	if err != nil {
		t.Fatal(err)
	}
	addr := address(key)
	if err := execute(m.ctx, m.home, []string{"share", "notes", t.TempDir()}); err != nil {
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
	wait := func() {
		t.Helper()
		select {
		case r := <-m.done:
			if r.err != nil {
				t.Fatal(r.err)
			}
			m.busy = false
			m.finish(r)
		case <-time.After(5 * time.Second):
			t.Fatal("command timeout")
		}
	}
	add := func() {
		pick("+")
		*m.top().current().field = addr
		m.open()
		wait()
		if len(m.stack) != 3 || m.stack[1].slot(1) != 2 || m.stack[1].current().name != addr {
			t.Fatal("device card")
		}
		for _, e := range m.top().items {
			if e.mark != "" {
				t.Fatal("unexpected grant")
			}
		}
	}
	pick("Устройства")
	add()
	for _, want := range []string{"✓", "", "✓"} {
		m.open()
		wait()
		if e := m.top().current(); e.key != "share:notes" || e.mark != want {
			t.Fatal(e)
		}
	}
	base := t.TempDir()
	t.Setenv("HOME", base)
	if err := os.Mkdir(filepath.Join(base, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	pick("+")
	pick("media")
	m.top().browser.finish()
	wait()
	if e := m.top().current(); e.key != "share:media" || e.mark != "✓" {
		t.Fatal(e)
	}
	pick("−")
	m.open()
	wait()
	if len(m.stack) != 2 || m.top().nav != 1 {
		t.Fatal("remove")
	}
	add()
}
