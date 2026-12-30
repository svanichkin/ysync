package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestClassicNavigation(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	key := func(k tcell.Key) { m.key(tcell.NewEventKey(k, 0, 0)) }
	s.SetSize(96, 24)
	m.draw(s)
	for i, e := range m.top().items {
		if e.name == "Демон" {
			m.top().pos = i
		}
	}
	key(tcell.KeyRight)
	m.shift = 0
	m.draw(s)
	var row strings.Builder
	for x := range 96 {
		r, _, _, _ := s.GetContent(x, 11)
		row.WriteRune(r)
	}
	if !strings.Contains(row.String(), "Демон") || !strings.Contains(row.String(), "→") || !strings.Contains(row.String(), "Запустить") {
		t.Fatal(row.String())
	}
	t.Log(row.String())
	key(tcell.KeyLeft)
	key(tcell.KeyDown)
	key(tcell.KeyEnter)
	if m.stack[0].current().name != "Синхронизировать" || m.top().nav != 0 || m.top().current().name != "+" {
		t.Fatal("folder list")
	}
	t.Setenv("HOME", t.TempDir())
	key(tcell.KeyEnter)
	key(tcell.KeyTab)
	path := "/Users/Папка с пробелом/📷/q"
	for _, r := range path {
		m.key(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	for _, w := range []int{8, 12, 32, 96} {
		s.SetSize(w, 12)
		m.shift = 0
		m.draw(s)
	}
	if m.quit || *m.top().current().field != path {
		t.Fatal("path changed")
	}
	key(tcell.KeyEsc)
	if m.top().browser == nil {
		t.Fatal("back to folders")
	}
	key(tcell.KeyEsc)
	if len(m.stack) != 2 {
		t.Fatal("back")
	}
}

func TestClassicMarksAndClose(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.refresh()
	root := m.top()
	if root.nav != len(root.items)-1 || root.items[root.nav].name != "x" {
		t.Fatal("root footer")
	}
	var daemon *entry
	for i := range root.items {
		if root.items[i].key == "daemon" {
			daemon = &root.items[i]
		}
	}
	if daemon == nil || daemon.label() != "● Демон" || daemon.tone != [3]int{230, 40, 40} {
		t.Fatal("offline indicator")
	}
	lock, err := daemonLock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	m.refresh()
	if daemon.tone != [3]int{40, 200, 70} {
		t.Fatal("online indicator")
	}
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(96, 24)
	m.draw(s)
	for _, y := range []int{1, 22} {
		for x := 1; x < 95; x++ {
			r, _, _, _ := s.GetContent(x, y)
			if r != ' ' {
				t.Fatalf("unexpected strip %q", r)
			}
		}
	}
	c := daemon.child
	if c.items[c.nav].name != "<" || c.items[c.nav+1].name != "x" {
		t.Fatal("submenu footer")
	}
	m.push(c)
	c.pos = c.nav + 1
	m.open()
	if m.quit || m.top() != root {
		t.Fatal("submenu x must return to root")
	}
	root.pos = root.nav
	m.open()
	if !m.quit {
		t.Fatal("close")
	}
}

func TestFolderBrowserAndConflictChoices(t *testing.T) {
	m := classic{home: t.TempDir()}
	m.init()
	if m.top().nav != 1 || m.top().current().name != "Создать профиль" {
		t.Fatal("first launch")
	}
	base := t.TempDir()
	child := makeInputDir(t, base, "Моя папка")
	makeInputDir(t, base, ".hidden")
	value := base
	choose := func(dir string) { value = dir }
	m.startBrowser(base, choose)
	c := m.top()
	if c.nav != 1 || c.current().dir != child || c.preview() != nil {
		t.Fatal("only visible leaf expected")
	}
	m.open()
	if m.top() != c || c.current().mark != "✓" || value != base {
		t.Fatal("leaf must be ticked without opening a new column")
	}
	m.key(tcell.NewEventKey(tcell.KeyEsc, 0, 0))
	if len(m.stack) != 1 || value != base {
		t.Fatal("cancel")
	}
	nested := makeInputDir(t, child, "Внутри")
	m.startBrowser(base, choose)
	c = m.top()
	if c.preview() == nil || c.preview().current().dir != nested {
		t.Fatal("missing preview")
	}
	m.open()
	if m.top().path != child || value != base || c.current().mark != "✓" {
		t.Fatal("enter")
	}
	m.open()
	if m.top().current().mark != "✓" || c.current().mark != "" {
		t.Fatal("tick did not move")
	}
	m.back()
	if m.top() != c || c.current().dir != child {
		t.Fatal("parent")
	}
	c.pos = c.nav + 1
	m.open()
	if value != nested || len(m.stack) != 1 || m.busy {
		t.Fatal("choose")
	}
	m.finish(menuResult{args: []string{"conflicts"}, text: `vault abc "docs/My File" earlier="old file"`})
	if m.top().current().name != "vault/docs/My File" {
		t.Fatal(m.top().current().name)
	}
	m.open()
	if m.top().nav != 4 || m.top().items[1].name != "Сохранить обе" {
		t.Fatal("choices")
	}
}

func TestDaemonButtonStaysInPlace(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.refresh()
	root := m.top()
	m.open()
	panel := m.top()
	width := panel.width(96)
	check := func(action, want string, color [3]int, err error) {
		t.Helper()
		m.finish(menuResult{args: []string{"daemon", action}, err: err})
		if len(m.stack) != 2 || m.top() != panel || panel.pos != 0 || panel.width(96) != width || panel.current().name != want || root.current().tone != color {
			t.Fatalf("%s: %q %v", action, m.top().current().name, root.current().tone)
		}
	}
	red := [3]int{230, 40, 40}
	check("start", "Запустить", red, errBusy)
	if m.notice == "" {
		t.Fatal("missing error")
	}
	lock, err := daemonLock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	check("start", "Остановить", [3]int{40, 200, 70}, nil)
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	check("stop", "Запустить", red, nil)
}

func TestSyncList(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	a := makeInputDir(t, base, "Папка А")
	b := makeInputDir(t, base, "Папка Б")
	if err := save(m.home, config{Shares: map[string]share{"a": {Path: a, Policy: "auto"}, "b": {Path: b, Policy: "auto"}}}); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.finish(menuResult{args: []string{"share", "b", b}})
	c := m.top()
	if c.nav != 2 || len(c.items) != 5 || c.pos != 1 {
		t.Fatal("folder list layout")
	}
	for i, want := range []string{"Папка А", "Папка Б", "+", "<", "x"} {
		if c.items[i].name != want {
			t.Fatal(i, c.items[i].name)
		}
	}
	m.confirmFolder(a)
	if m.busy || m.top().current().name != "Синхронизировать" || !validName.MatchString(*m.top().items[1].field) {
		t.Fatal("expected confirmation and generated ID")
	}
	m.back()
	if m.top() != c {
		t.Fatal("cancel")
	}
}

func TestDaemonIcons(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	m := classic{home: t.TempDir()}
	d := new(column)
	m.stack = []*column{d}
	for _, w := range []int{96, 18} {
		s.SetSize(w, 24)
		for _, on := range []bool{false, true} {
			m.daemonItems(d, on)
			m.navigation(d, false)
			m.draw(s)
			icons := "▶"
			if on {
				icons = "■↻"
			}
			x := (w-1)/2 - d.width(w)/2 + d.width(w) - 1
			for i, want := range []rune(icons) {
				got, _, _, _ := s.GetContent(x, 11+i)
				if got != want {
					t.Fatalf("width %d got %q want %q", w, got, want)
				}
			}
		}
	}
}

func TestDeviceAddFooter(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	for i, e := range m.top().items {
		if e.name == "Устройства" {
			m.top().pos = i
			break
		}
	}
	m.open()
	c := m.top()
	if c.nav != 2 || len(c.items) != 5 {
		t.Fatal("device menu layout")
	}
	for i, want := range []string{"Мой адрес", "Доверенные", "+", "<", "x"} {
		if c.items[i].name != want {
			t.Fatal(i, c.items[i].name)
		}
	}
	c.pos = c.nav
	if c.current().rightIcon() != "" {
		t.Fatal("unexpected arrow")
	}
	m.open()
	if e := m.top().current(); e.name != "Адрес" || e.field == nil {
		t.Fatal("missing address field")
	}
}

func TestFolderReselect(t *testing.T) {
	base := t.TempDir()
	first := makeInputDir(t, base, "Alpha")
	second := makeInputDir(t, base, "Beta")
	hidden := makeInputDir(t, base, ".Hidden")
	makeInputDir(t, first, "Inside")
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.startBrowser(base, m.confirmFolder)
	m.open()
	if m.top().path != first {
		t.Fatal("expected nested column")
	}
	finish := func() { m.key(tcell.NewEventKey(tcell.KeyRune, 'x', 0)) }
	finish()
	draft := m.top()
	check := func(dir, id string) {
		t.Helper()
		if m.top() != draft || draft.items[0].name != shortPath(dir) || *draft.items[1].field != id || m.busy {
			t.Fatalf("expected draft %q %q", dir, id)
		}
		cfg, err := load(m.home)
		if err != nil || len(cfg.Shares) > 0 {
			t.Fatal("browsing changed sync settings")
		}
	}
	reopen := func(dir string) {
		t.Helper()
		draft.pos = 0
		m.open()
		if m.top().path != base || m.top().current().dir != dir || m.top().current().mark != "✓" {
			t.Fatalf("expected %s selected among siblings", dir)
		}
	}
	check(first, "Alpha")
	reopen(first)
	m.move(1)
	m.open()
	finish()
	check(second, "Beta")
	*draft.items[1].field = "shared"
	reopen(second)
	m.move(-1)
	m.open()
	m.key(tcell.NewEventKey(tcell.KeyEsc, 0, 0))
	check(second, "shared")
	reopen(second)
	m.move(-1)
	m.open()
	finish()
	check(first, "shared")
	m.back()
	m.confirmFolder(hidden)
	draft = m.top()
	reopen(hidden)
	finish()
	check(hidden, suggestedID(hidden))
}
