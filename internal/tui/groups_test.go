package tui

import (
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func createTestGroup(t *testing.T, m *classic) {
	t.Helper()
	if m.top().current().key != "new-group" {
		t.Fatal("expected add group first")
	}
	m.top().pos = m.top().nav
	m.open()
	f := m.top().current().field
	if f == nil {
		t.Fatal("expected group form")
	}
	*f = "Основное"
	m.open()
	if m.top().current().name != "+" || m.top().items[0].field == nil || *m.top().items[0].field != "Основное" {
		t.Fatal("create group", m.lastError)
	}
}

func TestGroupExchange(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	a, b := t.TempDir(), t.TempDir()
	run := func(home string, args ...string) {
		t.Helper()
		if err := engine.Execute(ctx, home, args); err != nil {
			t.Fatal(args, err)
		}
	}
	identity := func(home string) string {
		run(home, "init")
		key, err := profile.ReadKey(home)
		if err != nil {
			t.Fatal(err)
		}
		return profile.Address(key)
	}
	aa, bb := identity(a), identity(b)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	uri := "tcp://" + ln.Addr().String()
	ln.Close()
	run(a, "device", "add", bb)
	run(b, "device", "add", aa)
	run(a, "listen", "add", uri)
	run(b, "peer", "add", uri)
	done := make(chan error, 2)
	for _, home := range []string{a, b} {
		go func() {
			done <- daemon.Supervise(ctx, home, log.New(io.Discard, "", 0), func(bool) error { return nil })
		}()
	}
	defer func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}()
	await := func(what string, check func() bool) {
		t.Helper()
		for !check() {
			select {
			case <-ctx.Done():
				t.Fatal(what)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	await("pair", func() bool { d := daemon.ReadDiagnostics(a, true); return d != nil && len(d.Online) > 0 })
	gid, fid, other := profile.NewSyncID(), profile.NewSyncID(), profile.NewSyncID()
	if err := profile.EditGroup(a, bb, gid, "", "Основное"); err != nil {
		t.Fatal(err)
	}
	await("empty group", func() bool { c, _ := profile.Load(b); return c.Groups[aa][gid].Title == "Основное" })
	m := classic{home: b, ctx: ctx}
	m.init()
	m.focusChild("Устройства")
	for i, e := range m.top().items {
		if e.key == "peer:"+aa {
			m.top().pos = i
			m.open()
			break
		}
	}
	m.focusChild("Синхронизация")
	m.focusChild("Основное")
	if m.top().current().name != "+" {
		t.Fatal("empty group menu")
	}
	m.top().pos = 0
	*m.top().current().field = "Личные"
	m.move(1)
	await("reverse rename", func() bool { c, _ := profile.Load(a); return c.Groups[bb][gid].Title == "Личные" })
	dir := t.TempDir()
	src := makeInputDir(t, dir, "Documents")
	skip := makeInputDir(t, dir, "Media")
	if err := os.WriteFile(filepath.Join(src, "note"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	run(a, "device", "bind", bb, fid, gid, src, "")
	run(a, "device", "bind", bb, other, gid, skip, "")
	await("folder offers", func() bool { c, _ := profile.Load(b); return len(c.Groups[aa][gid].Offers) == 2 })
	cb, err := profile.Load(b)
	if err != nil || len(cb.Shares) != 0 {
		t.Fatal("offer granted access", err)
	}
	ca, _ := profile.Load(a)
	if strings.Contains(string(ca.Catalog(bb)), dir) || strings.Contains(string(ca.Catalog("another")), gid) {
		t.Fatal("private catalog leak")
	}
	m.updateStatus(readStatus(m.home, true))
	parent := t.TempDir()
	t.Setenv("HOME", parent)
	t.Setenv("USERPROFILE", parent)
	dest := filepath.Join(makeInputDir(t, parent, "Локальные"), "Documents")
	m.focusTestOffer(t, "Documents")
	for i, e := range m.top().items {
		if e.name == "Локальные" {
			m.top().pos = i
			m.open()
			break
		}
	}
	if m.top().browser == nil {
		t.Fatal("picker")
	}
	m.top().browser.finish()
	select {
	case result := <-m.done:
		if result.err != nil {
			t.Fatal(result.err)
		}
		m.busy = false
		m.finish(result)
	case <-ctx.Done():
		t.Fatal("bind timeout")
	}
	await("file in local destination", func() bool { b, _ := os.ReadFile(filepath.Join(dest, "note")); return string(b) == "hello" })
	await("incoming note in live journal", func() bool {
		page, e := readChanges(ctx, b, fid, nil)
		if e != nil {
			t.Fatal(e)
		}
		return slices.ContainsFunc(page.rows, func(v fileChange) bool {
			return v.path == "note" && v.peer == aa && v.author == aa && v.style == addedStyle
		})
	})
	cb, err = profile.Load(b)
	if err != nil || len(cb.Shares) != 1 || cb.Shares[fid].Path == "" || cb.Shares[fid].GroupFor(aa) != gid {
		t.Fatal("unexpected shares", err)
	}
	replacement := filepath.Join(makeInputDir(t, parent, "Новая"), "Documents")
	m.open()
	if m.top().current().key != "folder-path" {
		t.Fatal("missing path action")
	}
	m.open()
	if m.top().browser == nil || m.top().current().name != "Локальные" {
		t.Fatal("current path not selected")
	}
	for i, e := range m.top().items {
		if e.name == "Новая" {
			m.top().pos = i
			m.open()
			break
		}
	}
	m.top().browser.finish()
	select {
	case r := <-m.done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		m.busy = false
		m.finish(r)
	case <-ctx.Done():
		t.Fatal("path change timeout")
	}
	want, err := profile.Canonical(replacement)
	if err != nil || m.top().current().name != want {
		t.Fatal("new path not shown", err)
	}
	await("restored file in new folder", func() bool { b, _ := os.ReadFile(filepath.Join(replacement, "note")); return string(b) == "hello" })
	cb, err = profile.Load(b)
	if err != nil || cb.Shares[fid].Path != want || cb.Shares[fid].GroupFor(aa) != gid {
		t.Fatal("broken binding", err)
	}
	// Disconnect without forgetting the index, then accept the same offer elsewhere.
	run(b, "device", "deny", aa, fid, want)
	rejoin := makeInputDir(t, parent, "Повторно")
	run(b, "device", "bind", aa, fid, gid, rejoin, "Documents")
	restored := filepath.Join(rejoin, "Documents")
	await("reconnected folder", func() bool {
		data, err := os.ReadFile(filepath.Join(restored, "note"))
		return err == nil && string(data) == "hello"
	})
	cb, err = profile.Load(b)
	real, resolveErr := profile.Canonical(restored)
	if err != nil || resolveErr != nil || cb.Shares[fid].Path != real || !slices.Contains(cb.Shares[fid].Devices, aa) {
		t.Fatal("incorrect reconnect", err, resolveErr)
	}
	if err := profile.EditGroup(a, bb, gid, "Личные", "Архив"); err != nil {
		t.Fatal(err)
	}
	await("rename after sync", func() bool {
		c, _ := profile.Load(b)
		return c.Groups[aa][gid].Title == "Архив" && c.Shares[fid].Path == cb.Shares[fid].Path
	})
	run(b, "device", "remove-group", aa, gid)
	await("remote deletion", func() bool {
		c, _ := profile.Load(a)
		return c.Groups[bb][gid].Deleted && len(c.Shares[fid].Devices) == 0 && len(c.Shares[other].Devices) == 0
	})
	for _, dir := range []string{src, dest, replacement, restored} {
		if data, err := os.ReadFile(filepath.Join(dir, "note")); err != nil || string(data) != "hello" {
			t.Fatal("lost synced file", err)
		}
	}
}
func (m *classic) focusTestOffer(t *testing.T, name string) {
	t.Helper()
	for i, e := range m.top().items {
		if e.name == name && e.mark == "↓" {
			m.top().pos = i
			m.open()
			return
		}
	}
	t.Fatal("offer not visible", name, m.top().nav)
}

func TestCatalogRequiresCurrentOffer(t *testing.T) {
	h := t.TempDir()
	if err := profile.InitHome(h); err != nil {
		t.Fatal(err)
	}
	peer := linkTestDevice(t, h)
	key, _ := profile.ReadKey(h)
	send := func(label string) error {
		remote := profile.Config{Groups: profile.GroupMap{profile.Address(key): {"g": {Title: "Фото", Revision: 1, Writer: peer}}}}
		if label != "" {
			remote.Shares = map[string]profile.Share{"f": {Path: label, Devices: []string{profile.Address(key)}, Groups: map[string]string{profile.Address(key): "g"}}}
		}
		return profile.MergeCatalog(t.Context(), h, profile.Address(key), peer, remote.Catalog(profile.Address(key)))
	}
	if err := send("Camera"); err != nil {
		t.Fatal(err)
	}
	if err := send(""); err != nil {
		t.Fatal(err)
	}
	if err := engine.Execute(t.Context(), h, []string{"device", "bind", peer, "f", "g", t.TempDir(), "Camera"}); err == nil {
		t.Fatal("stale offer accepted")
	}
	if err := profile.MergeCatalog(t.Context(), h, profile.Address(key), peer, []byte(`{"default":{"title":"Основное","folders":{"f":"../../other"}}}`)); err == nil {
		t.Fatal("accepted path")
	}
	c, err := profile.Load(h)
	if err != nil || len(c.Shares) != 0 {
		t.Fatal("unsolicited share", err)
	}
}

func TestRemoveGroupMenu(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	peer := linkTestDevice(t, home)
	run := func(args ...string) {
		t.Helper()
		if err := engine.Execute(t.Context(), home, args); err != nil {
			t.Fatal(err)
		}
	}
	run("device", "share", peer, "docs", dir)
	file := filepath.Join(dir, "keep")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	m := classic{home: home, ctx: t.Context()}
	m.init()
	for _, title := range []string{"Устройства", "Ноутбук", "Синхронизация", "Основное"} {
		m.focusChild(title)
	}
	c := m.top()
	if len(m.stack) != 5 || c.items[c.nav+1].name != "−" {
		t.Fatal("missing group removal")
	}
	c.pos = c.nav + 1
	m.open()
	if m.busy || m.armed == nil || m.armed.confirm != "Удалить навсегда" {
		t.Fatal("missing confirmation")
	}
	m.move(-1)
	if m.armed != nil {
		t.Fatal("confirmation not cancelled")
	}
	m.move(1)
	m.open()
	m.open()
	select {
	case r := <-m.done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		m.busy = false
		m.finish(r)
	case <-time.After(4 * time.Second):
		t.Fatal("delete timed out")
	}
	cfg, err := profile.Load(home)
	if err != nil || len(cfg.Shares["docs"].Devices) != 0 || len(m.stack) != 4 || m.top().nav != 0 || m.top().current().name != "+" {
		t.Fatal("removed group still active", err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatal("lost file", err)
	}
	run("device", "allow", peer, "docs")
	cfg, err = profile.Load(home)
	id := cfg.Shares["docs"].GroupFor(peer)
	if err != nil || id == profile.LegacyGroup || cfg.Groups[peer][id].Title == "" {
		t.Fatal("missing reconnected folder", err)
	}
}

func TestNewGroupActions(t *testing.T) {
	home := t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	peer := linkTestDevice(t, home)
	m := classic{home: home, ctx: t.Context()}
	m.init()
	for _, label := range []string{"Устройства", "Ноутбук", "Синхронизация"} {
		m.focusChild(label)
	}
	list := m.top()
	m.open()
	form := m.top()
	for i, label := range []string{"Название", "+", "−", "<", "x"} {
		if form.items[i].name != label {
			t.Fatal("draft layout", i)
		}
	}
	m.move(1)
	m.open()
	if m.top() != form || form.pos != 0 || m.lastError != nil || m.blinking != &form.items[0] {
		t.Fatal("empty name accepted")
	}
	*form.current().field = "Черновик"
	m.move(1)
	m.move(1)
	m.open()
	if m.armed == nil || m.armed.confirm != "Удалить навсегда" || m.top() != form {
		t.Fatal("missing confirmation")
	}
	m.open()
	cfg, err := profile.Load(home)
	if err != nil || m.top() != list || len(cfg.GroupsFor(peer)) != 0 {
		t.Fatal("draft persisted", err)
	}
	m.open()
	if form.pos != 0 || *form.current().field != "" {
		t.Fatal("draft not reset")
	}
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	makeInputDir(t, base, "Media")
	*form.current().field = "Тест"
	m.move(1)
	m.open()
	if m.top().browser == nil || m.top().current().name != "Media" {
		t.Fatal("expected folder picker", m.lastError)
	}
	m.open()
	m.top().browser.finish()
	select {
	case r := <-m.done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		m.busy = false
		m.finish(r)
	case <-time.After(5 * time.Second):
		t.Fatal("bind timeout")
	}
	cfg, err = profile.Load(home)
	if err != nil || len(cfg.GroupsFor(peer)) != 1 || len(cfg.Shares) != 1 || m.top().current().name != "Media" || *m.top().items[0].field != "Тест" {
		t.Fatal("wrong group", err)
	}
}

func TestEditGroupDuringConfigWrite(t *testing.T) {
	home := t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	peer := linkTestDevice(t, home)
	lock, err := profile.Lock(home, "config.lock")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- profile.EditGroup(home, peer, "photos", "", "Photos") }()
	select {
	case err := <-done:
		lock.Close()
		t.Fatalf("edit completed while metadata writer held lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	cfg, err := profile.Load(home)
	if err == nil {
		err = cfg.SetName(peer, "Laptop")
	}
	if err == nil {
		err = profile.Save(home, cfg)
	}
	lock.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	cfg, err = profile.Load(home)
	if err != nil || cfg.Names[peer] != "Laptop" || cfg.Groups[peer]["photos"].Title != "Photos" {
		t.Fatal("lost concurrent edit", err)
	}
}
