package tui

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestDeviceFolders(t *testing.T) {
	m := classic{ctx: t.Context(), home: t.TempDir(), cols: 96}
	other := t.TempDir()
	for _, h := range []string{m.home, other} {
		if err := profile.InitHome(h); err != nil {
			t.Fatal(err)
		}
	}
	key, err := profile.ReadKey(other)
	if err != nil {
		t.Fatal(err)
	}
	addr := profile.Address(key)
	if err := engine.Execute(m.ctx, m.home, []string{"device", "add", addr, "Локальное имя"}); err == nil {
		t.Fatal("accepted local alias")
	}
	base := t.TempDir()
	notes := filepath.Join(base, "Documents")
	if err := os.Mkdir(notes, 0700); err != nil {
		t.Fatal(err)
	}
	if err := engine.Execute(m.ctx, m.home, []string{"share", "notes", notes}); err != nil {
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
		if !m.busy || m.top().nav != 1 {
			t.Fatal("address should submit immediately")
		}
		wait()
		if len(m.stack) != 3 || m.stack[1].slot(1) != 2 || m.stack[1].current().name != addr || m.stack[1].current().key != "peer:"+addr {
			t.Fatal("device card")
		}
		profile.LearnDeviceName(m.home, addr, "Ноутбук")
		m.updateStatus(readStatus(m.home, true))
		if m.stack[1].current().name != "Ноутбук" || m.top().nav != 2 {
			t.Fatal("device card")
		}
		for i, label := range []string{"Адрес", "Синхронизация"} {
			if e := m.top().items[i]; e.name != label || e.rightIcon() != ">" || e.field != nil {
				t.Fatal(e)
			}
		}
		pick("Адрес")
		if m.top().nav != 1 || m.top().current().name != addr || m.top().current().rightIcon() != "⧉" {
			t.Fatal("copy address")
		}
		m.back()
		profile.LearnDeviceName(m.home, addr, "Дома")
		m.updateStatus(readStatus(m.home, true))
		cfg, err := profile.Load(m.home)
		if err != nil || cfg.Names[addr] != "Дома" || m.stack[1].current().name != "Дома" || m.top().items[0].name != "Адрес" {
			t.Fatal("remote rename", err)
		}
		pick("Синхронизация")
		createTestGroup(t, &m)
		for _, e := range m.top().items {
			if e.mark != "" {
				t.Fatal("unexpected grant")
			}
		}
	}
	for i, label := range []string{"Устройства", "Настройки", "Конфликты", "x"} {
		if m.top().items[i].name != label {
			t.Fatal(i, label)
		}
	}
	pick("Устройства")
	pick("Мой адрес")
	local, _ := profile.ReadKey(m.home)
	if m.top().current().field == nil || m.top().apart != 1 || m.top().items[1].name != profile.Address(local) || m.top().nav != 2 || m.top().items[1].rightIcon() != "⧉" {
		t.Fatal("address")
	}
	*m.top().current().field = "Рабочий Mac"
	m.open()
	saved, err := profile.Load(m.home)
	if err != nil || saved.Names[profile.Address(local)] != "Рабочий Mac" || m.top().current().name != profile.Address(local) {
		t.Fatal("local name", err)
	}
	if runtime.GOOS == "darwin" {
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "pbcopy"), []byte("#!/bin/sh\n/bin/cat > \"$RESULT\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(bin, "result")
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		t.Setenv("RESULT", target)
		before := m.top()
		pick(profile.Address(local))
		if m.top() != before || m.copied != &before.items[1] || m.copyReset == nil {
			t.Fatal("missing copy feedback")
		}
		if b, err := os.ReadFile(target); err != nil || string(b) != profile.Address(local) {
			t.Fatal(string(b), err)
		}
	}
	m.back()
	add()
	t.Setenv("HOME", base)
	for i := range 2 {
		pick("+")
		pick("Documents")
		m.top().browser.finish()
		wait()
		if e := m.top().current(); e.key != "share:notes" || e.name != "Documents" || e.mark != "✓" || e.rightIcon() != ">" {
			t.Fatal(e)
		}
		if i == 0 {
			pick("Documents")
			path, err := profile.Canonical(notes)
			if err != nil || m.top().current().name != path || m.top().current().rightIcon() != ">" {
				t.Fatal("folder path", m.top().current().name, path, err)
			}
			m.open()
			if m.top().browser == nil || filepath.Join(m.top().current().dir, "Documents") != path || m.top().current().mark != "✓" {
				t.Fatal("expected selected parent of Documents")
			}
			m.top().browser.finish()
			if m.busy || m.top().current().name != path {
				t.Fatal("same path triggered reconfiguration")
			}
			pick("−")
			if m.busy || m.armed == nil || m.armed.confirm != "Удалить навсегда" {
				t.Fatal("missing confirmation")
			}
			m.open()
			wait()
			if len(m.stack) != 5 || m.top().nav != 1 {
				t.Fatal("folder still listed")
			}
		}
	}
	if err := os.Mkdir(filepath.Join(base, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	pick("+")
	pick("media")
	m.top().browser.finish()
	wait()
	mediaID := strings.TrimPrefix(m.top().current().key, "share:")
	if e := m.top().current(); !profile.ValidName.MatchString(mediaID) || e.name != "media" || e.mark != "✓" {
		t.Fatal(e)
	}
	pick("media")
	if m.top().nav != 2 || m.top().items[1].key != "history" || m.top().current().key != "folder-path" {
		t.Fatal("expected folder path and history")
	}
	m.back()
	m.back()
	m.back()
	card := m.top()
	for i, want := range []string{"−", "<", "x"} {
		if card.items[card.nav+i].name != want {
			t.Fatal("device footer")
		}
	}
	pick("−")
	if m.armed == nil || m.armed.confirm != "Удалить навсегда" || m.busy {
		t.Fatal("missing confirmation")
	}
	m.move(1)
	m.move(-1)
	if m.armed != nil {
		t.Fatal("selection should cancel")
	}
	m.open()
	m.back()
	if m.armed != nil || m.busy {
		t.Fatal("back should cancel")
	}
	m.open()
	pick("−")
	if m.busy {
		t.Fatal("premature removal")
	}
	m.open()
	wait()
	if len(m.stack) != 2 || m.top().nav != 1 {
		t.Fatal("remove")
	}
	add()
}

func TestDisconnectFolderForOneDevice(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "keep")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if err := engine.Execute(t.Context(), home, args); err != nil {
			t.Fatal(err)
		}
	}
	a, b := linkTestDevice(t, home), linkTestDevice(t, home)
	run("share", "docs", dir)
	run("device", "allow", a, "docs")
	run("device", "allow", b, "docs")
	run("device", "exclude", b, "docs", "keep")
	run("device", "deny", a, "docs")
	cfg, err := profile.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Shares["docs"]
	if !slices.Equal(s.Devices, []string{b}) || !slices.Equal(s.PeerExclude[b], []string{"keep"}) {
		t.Fatal(s)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "data" {
		t.Fatal("file changed", err)
	}
}

func TestFolderPathChangeChecks(t *testing.T) {
	home, base := t.TempDir(), t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	peer := linkTestDevice(t, home)
	old := makeInputDir(t, base, "original")
	next := makeInputDir(t, base, "replacement")
	child := makeInputDir(t, old, "nested")
	if err := engine.Execute(t.Context(), home, []string{"device", "share", peer, "docs", old}); err != nil {
		t.Fatal(err)
	}
	cfg, err := profile.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Shares["docs"]
	for _, args := range [][]string{
		{"device", "repath", peer, "docs", profile.LegacyGroup, s.Path, child, peer},
		{"device", "repath", peer, "docs", profile.LegacyGroup, s.Path, next, peer, "other"},
		{"device", "repath", peer, "docs", profile.LegacyGroup, "changed", next, peer},
	} {
		if err := engine.Execute(t.Context(), home, args); err == nil {
			t.Fatal("unexpected change", args)
		}
	}
	m := classic{ctx: t.Context(), home: home}
	c := m.groupFolders(cfg, peer, profile.LegacyGroup, profile.SyncGroup{})
	m.stack = []*column{c}
	m.open()
	m.open()
	if m.top().browser == nil {
		t.Fatal("no picker")
	}
	m.top().browser.close()
	if m.top().current().key != "folder-path" || m.busy {
		t.Fatal("cancel changed selection")
	}
	after, err := profile.Load(home)
	if err != nil || after.Shares["docs"].Path != s.Path {
		t.Fatal("path changed", err)
	}
}

func TestFolderPickerOverlap(t *testing.T) {
	base, err := profile.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := makeInputDir(t, base, "Vault")
	busy := makeInputDir(t, parent, "Downloads")
	sub := makeInputDir(t, busy, "sub")
	home := makeInputDir(t, base, "profile")
	cfg := profile.Config{Shares: map[string]profile.Share{"used": {Path: busy, Devices: []string{"peer"}}}}
	scope := cfg.FolderScope(home, "peer", "incoming", "Drobo")
	for _, dir := range []string{busy, sub, home} {
		if scope.Access(dir) != profile.Unavailable {
			t.Fatal(dir)
		}
		if _, err := scope.Prepare(dir); err == nil {
			t.Fatal("nested binding", dir)
		}
		if _, err := os.Stat(filepath.Join(dir, "Drobo")); !os.IsNotExist(err) {
			t.Fatal("created nested root", dir)
		}
	}
	if cfg.FolderScope(home, "peer", "incoming", "Vault").Access(base) != profile.TraverseOnly {
		t.Fatal("ancestor selected")
	}
	if cfg.FolderScope(home, "peer", "", "").Access(parent) != profile.TraverseOnly {
		t.Fatal("local ancestor selected")
	}
	if scope.Access(parent) != profile.Selectable {
		t.Fatal("sibling blocked")
	}
	m := classic{home: home, stack: []*column{{items: []entry{{name: "root"}}}}}
	var picked string
	m.startBrowser(parent, scope, func(dir string) { picked = dir })
	c := m.top()
	if c.current().name != "Downloads" || c.current().icon != "" || c.preview() != nil {
		t.Fatal("occupied directory still openable")
	}
	m.open()
	if m.top() != c || m.blinking == nil || c.browser.selected != "" {
		t.Fatal("occupied directory ticked")
	}
	c.browser.input()
	input := m.top()
	*input.items[0].field = sub
	m.open()
	if m.top() != input || m.blinking != &input.items[0] || picked != "" {
		t.Fatal("typed nested path accepted")
	}
	*input.items[0].field = parent
	m.open()
	if picked != parent {
		t.Fatal("free destination rejected", picked)
	}
	if _, err := os.Stat(filepath.Join(parent, "Drobo")); !os.IsNotExist(err) {
		t.Fatal("preview created directory")
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(busy, filepath.Join(parent, "Drobo")); err != nil {
			t.Fatal(err)
		}
		if _, err := scope.Prepare(parent); err == nil {
			t.Fatal("followed symlink")
		}
	}
}
