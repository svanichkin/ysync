package tui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestFolderMenuPreservesExistingExclusions(t *testing.T) {
	m := classic{ctx: t.Context(), home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "9p2000")
	file := filepath.Join(root, "notes", ".test file")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := engine.Execute(m.ctx, m.home, []string{"share", "remote", root, "notes"}); err != nil {
		t.Fatal(err)
	}
	realRoot, err := profile.Canonical(root)
	if err != nil {
		t.Fatal(err)
	}
	addr := linkTestDevice(t, m.home)
	if err := engine.Execute(m.ctx, m.home, []string{"device", "allow", addr, "remote"}); err != nil {
		t.Fatal(err)
	}
	if err := engine.Execute(m.ctx, m.home, []string{"device", "exclude", addr, "remote", "notes/.test file"}); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.focusChild("Настройки")
	if m.top().nav != 3 || m.top().items[0].key != "daemon" || m.top().items[2].name != "Конфликты" || m.top().items[1].key != "peers" {
		t.Fatal(m.top().items)
	}
	m.back()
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
	pick("Устройства")
	pick("Ноутбук")
	pick("Синхронизация")
	pick("Основное")
	pick("9p2000")
	if m.top().nav != 2 || m.top().current().name != realRoot || m.top().current().rightIcon() != ">" {
		t.Fatal("folder path")
	}
	for i, want := range []string{"−", "<", "x"} {
		if m.top().items[i+2].name != want {
			t.Fatal("folder footer")
		}
	}
	m.back()
	cfg, err := profile.Load(m.home)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Filters()["remote"][addr], []string{"notes/.test file"}) || !slices.Equal(cfg.Shares["remote"].Include, []string{"notes"}) {
		t.Fatal("lost filters")
	}
	if err := engine.Execute(m.ctx, m.home, []string{"device", "unexclude", addr, "remote", "notes/.test file"}); err != nil {
		t.Fatal(err)
	}
	cfg, err = profile.Load(m.home)
	if err != nil || len(cfg.Filters()["remote"][addr]) != 0 {
		t.Fatal("unexclude", err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatal("file changed", err)
	}
}
