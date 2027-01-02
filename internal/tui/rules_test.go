package tui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestExtensionFromMenu(t *testing.T) {
	m := classic{ctx: t.Context(), home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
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
func TestConflictMenuFooter(t *testing.T) {
	m := classic{home: t.TempDir(), ctx: t.Context()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := engine.Execute(m.ctx, m.home, []string{"share", "notes", dir}); err != nil {
		t.Fatal(err)
	}
	for _, path := range [][]string{{"Настройки", "Конфликты"}, {"Настройки", "Конфликты", "По папкам", filepath.Base(dir), "Свои правила"}} {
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
