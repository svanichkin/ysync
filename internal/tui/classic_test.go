package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func linkTestDevice(t *testing.T, home string) string {
	t.Helper()
	other := t.TempDir()
	if err := profile.InitHome(other); err != nil {
		t.Fatal(err)
	}
	key, err := profile.ReadKey(other)
	if err != nil {
		t.Fatal(err)
	}
	addr := profile.Address(key)
	if err := engine.Execute(t.Context(), home, []string{"device", "add", addr}); err != nil {
		t.Fatal(err)
	}
	profile.LearnDeviceName(home, addr, "Ноутбук")
	return addr
}

func TestClassicNavigation(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	linkTestDevice(t, m.home)
	m.init()
	key := func(k tcell.Key) { m.key(tcell.NewEventKey(k, 0, 0)) }
	s.SetSize(96, 24)
	m.draw(s)
	key(tcell.KeyDown)
	key(tcell.KeyRight)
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
	key(tcell.KeyLeft)
	key(tcell.KeyUp)
	key(tcell.KeyEnter)
	if m.stack[0].current().name != "Устройства" || m.top().current().name != "Мой адрес" {
		t.Fatal("devices")
	}
	key(tcell.KeyDown)
	key(tcell.KeyRight)
	if m.top().current().name != "Адрес" || m.top().current().rightIcon() != ">" {
		t.Fatal("address submenu")
	}
	key(tcell.KeyRight)
	if m.top().current().rightIcon() != "⧉" {
		t.Fatal("copy address")
	}
	key(tcell.KeyLeft)
	key(tcell.KeyDown)
	key(tcell.KeyRight)
	if len(m.stack) != 4 || m.top().nav != 0 || m.top().current().name != "+" {
		t.Fatal("empty sync list")
	}
	createTestGroup(t, &m)
	if len(m.stack) != 5 || m.top().nav != 1 || m.top().current().name != "+" {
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
	if len(m.stack) != 5 {
		t.Fatal("back")
	}
}

func TestClassicMarksAndClose(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.updateStatus(readStatus(m.home, true))
	root := m.top()
	if root.nav != len(root.items)-1 || root.items[root.nav].name != "x" {
		t.Fatal("root footer")
	}
	m.focusChild("Настройки")
	settings := m.top()
	var daemonRow *entry
	for i := range settings.items {
		if settings.items[i].key == "daemon" {
			daemonRow = &settings.items[i]
		}
	}
	if daemonRow == nil || daemonRow.label() != "● Демон" || daemonRow.tone != [3]int{230, 40, 40} {
		t.Fatal("offline indicator")
	}
	lock, err := daemon.Lock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	m.updateStatus(readStatus(m.home, true))
	if daemonRow.tone != waitingTone {
		t.Fatal("waiting indicator")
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
	c := daemonRow.child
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
	m.startBrowser(base, profile.FolderScope{}, choose)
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
	m.startBrowser(base, profile.FolderScope{}, choose)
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
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.updateStatus(readStatus(m.home, true))
	m.focusChild("Настройки")
	settings := m.top()
	m.open()
	panel := m.top()
	width := panel.width(96)
	check := func(action, want string, color [3]int, err error) {
		t.Helper()
		m.finishService(serviceResult{status: readStatus(m.home, true), err: err})
		if len(m.stack) != 3 || m.top() != panel || panel.pos != 0 || panel.width(96) != width || panel.current().name != want || settings.current().tone != color {
			t.Fatalf("%s: %q %v", action, m.top().current().name, settings.current().tone)
		}
	}
	red := [3]int{230, 40, 40}
	check("start", "Запустить", red, profile.ErrBusy)
	if m.lastError == nil {
		t.Fatal("missing error")
	}
	lock, err := daemon.Lock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	check("start", "Остановить", waitingTone, nil)
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	check("stop", "Запустить", red, nil)
}

func TestSyncList(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	a := makeInputDir(t, base, "Папка А")
	b := makeInputDir(t, base, "Папка Б")
	if err := profile.Save(m.home, profile.Config{Shares: map[string]profile.Share{"a": {Path: a, Policy: "auto"}, "b": {Path: b, Policy: "auto"}}}); err != nil {
		t.Fatal(err)
	}
	addr := linkTestDevice(t, m.home)
	for _, id := range []string{"a", "b"} {
		if err := engine.Execute(t.Context(), m.home, []string{"device", "allow", addr, id}); err != nil {
			t.Fatal(err)
		}
	}
	m.init()
	m.focusChild("Устройства")
	m.focusChild("Ноутбук")
	m.focusChild("Синхронизация")
	m.focusChild("Основное")
	m.move(1)
	c := m.top()
	if c.nav != 3 || len(c.items) != 7 || c.pos != 2 {
		t.Fatal("folder list layout")
	}
	for i, want := range []string{"Название", "Папка А", "Папка Б", "+", "−", "<", "x"} {
		if c.items[i].name != want {
			t.Fatal(i, c.items[i].name)
		}
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(96, 24)
	checkDividers := func(menu string, inner int) {
		t.Helper()
		m.shift = 0
		m.draw(screen)
		width := m.top().width(96) + 2
		for i := range width {
			x := 47 - width/2 + i
			want := '-'
			if i%2 != 0 {
				want = ' '
			}
			if r, _, _, _ := screen.GetContent(x, inner); inner > 0 && r != want {
				t.Fatalf("%s inner column %d: got %q, want %q", menu, i, r, want)
			}
			if r, _, _, _ := screen.GetContent(x, 12); r != '─' {
				t.Fatalf("%s footer column %d: got %q", menu, i, r)
			}
		}
	}
	checkDividers("folders", 9)
	m.back()
	if c := m.top(); c.nav != 1 || c.apart != 0 || c.current().name != "Основное" || c.slot(0) != 0 {
		t.Fatal("expected group first without address or divider")
	}
	checkDividers("sync list", 0)
	m.back()
	m.back()
	checkDividers("devices", 10)
	if !profile.ValidName.MatchString(profile.NewSyncID()) {
		t.Fatal("expected valid generated ID")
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
	if err := profile.InitHome(m.home); err != nil {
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
	if c.nav != 1 || c.apart != 0 || len(c.items) != 4 {
		t.Fatal("device menu layout")
	}
	for i, want := range []string{"Мой адрес", "+", "<", "x"} {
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

func TestFolderReturnToList(t *testing.T) {
	for _, exit := range []string{"back", "x", "escape"} {
		t.Run(exit, func(t *testing.T) {
			base := t.TempDir()
			first := makeInputDir(t, base, "Alpha")
			makeInputDir(t, first, "Inside")
			selected := makeInputDir(t, base, "9p2000")
			m := classic{ctx: t.Context(), home: t.TempDir(), cols: 96}
			if err := profile.InitHome(m.home); err != nil {
				t.Fatal(err)
			}
			m.init()
			m.finish(menuResult{args: []string{"init"}})
			if m.top().current().name != "+" || m.stack[0].current().name != "Устройства" {
				t.Fatal("initial device setup")
			}
			linkTestDevice(t, m.home)
			m.init()
			m.focusChild("Устройства")
			m.focusChild("Ноутбук")
			m.focusChild("Синхронизация")
			createTestGroup(t, &m)
			list := m.top()
			t.Setenv("HOME", base)
			t.Setenv("USERPROFILE", base)
			m.open()
			m.move(1)
			m.open()
			if m.top().path != first {
				t.Fatal("expected nested column")
			}
			m.back()
			m.move(-1)
			m.open()
			if m.top().current().dir != selected || m.top().current().mark != "✓" || m.busy {
				t.Fatal("wrong selection")
			}
			switch exit {
			case "escape":
				m.key(tcell.NewEventKey(tcell.KeyEsc, 0, 0))
			case "x":
				m.top().pos = m.top().nav + 1
				m.open()
			case "back":
				for len(m.stack) > 5 {
					c := m.top()
					c.pos = c.nav
					m.open()
				}
			}
			if m.top() != list || m.shift >= 0 {
				t.Fatal("expected single backwards slide")
			}
			if exit == "escape" {
				cfg, err := profile.Load(m.home)
				if err != nil || len(cfg.Shares) != 0 || m.busy {
					t.Fatal("cancel changed settings")
				}
				return
			}
			before := m.at
			select {
			case result := <-m.done:
				if result.err != nil {
					t.Fatal(result.err)
				}
				m.busy = false
				m.finish(result)
			case <-time.After(3 * time.Second):
				t.Fatal("selection not saved")
			}
			id := strings.TrimPrefix(m.top().current().key, "share:")
			if len(m.stack) != 5 || m.top().current().name != "9p2000" || !profile.ValidName.MatchString(id) || m.top().current().mark != "✓" || m.shift >= 0 || m.at != before {
				t.Fatal("unexpected forward navigation")
			}
			cfg, err := profile.Load(m.home)
			want, canonErr := profile.Canonical(selected)
			if err != nil || canonErr != nil || len(cfg.Shares) != 1 || cfg.Shares[id].Path != want {
				t.Fatal("wrong folder persisted")
			}
		})
	}
}

func TestSettingsWithoutProfile(t *testing.T) {
	m := classic{home: t.TempDir(), cols: 96}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.focusChild("Настройки")
	c := m.top()
	if c.nav != 3 || c.items[0].key != "daemon" || c.items[2].name != "Конфликты" || c.items[1].key != "peers" {
		t.Fatal(c.items)
	}
	m.message("Первая\n\n  \nВторая")
	if m.top().nav != 2 || m.top().items[1].name != "Вторая" {
		t.Fatal("blank selectable line")
	}
}

func TestMenuDividerRequiresContent(t *testing.T) {
	m := classic{}
	for _, n := range []int{0, 1, 3} {
		c := new(column)
		for range n {
			c.add("Documents", nil, nil)
		}
		m.navigation(c, false, entry{name: "+"})
		start := n
		if n > 0 {
			start++
		}
		for i := range 4 {
			if got := c.slot(n + i); got != start+i {
				t.Fatalf("%d entries, footer offset %d: got row %d, want %d", n, i, got, start+i)
			}
		}
	}
}

func TestClassicUniformBackground(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(128, 34)
	screen.SetStyle(tcell.StyleDefault.Background(tcell.NewRGBColor(53, 66, 76)))
	c := new(column)
	c.add("Адрес", nil, nil)
	c.add("Синхронизация", nil, nil)
	c.pos = 1
	m := classic{stack: []*column{c}}
	m.navigation(c, false)
	m.draw(screen)
	var text, frame, divider bool
	for y := range 34 {
		for x := range 128 {
			r, _, style, _ := screen.GetContent(x, y)
			_, bg, _ := style.Decompose()
			if y == 16 && bg == rgb(accent) {
				continue
			}
			if bg != tcell.NewRGBColor(0, 0, 0) {
				t.Fatalf("unexpected background at %d,%d (%q): %v", x, y, r, bg)
			}
			text = text || r == 'А'
			frame = frame || y == 0 && r != ' '
			divider = divider || y == 17 && r == '─'
		}
	}
	if !text || !frame || !divider {
		t.Fatalf("missing text=%v frame=%v divider=%v", text, frame, divider)
	}
}

func TestUnfilledGroupExit(t *testing.T) {
	for _, action := range []string{"Esc", "<", "x", "mouse", "−"} {
		t.Run(action, func(t *testing.T) {
			m := classic{home: t.TempDir()}
			list := m.syncMenu(profile.Config{}, "peer")
			m.stack = []*column{{items: []entry{{name: "root"}}}, list}
			m.open()
			form := m.top()
			*form.current().field = "  "
			exit := func() {
				switch action {
				case "Esc":
					m.key(tcell.NewEventKey(tcell.KeyEsc, 0, 0))
				case "mouse":
					m.hits = []hit{{row: 4, left: 1, right: 5, level: 1, index: 0}}
					m.mouse(tcell.NewEventMouse(3, 4, tcell.Button1, 0))
				default:
					for i, e := range form.items {
						if e.name == action {
							form.pos = i
							m.open()
							return
						}
					}
				}
			}
			exit()
			if m.top() != form || m.blinking != &form.items[0] || m.lastError != nil || m.armed != nil {
				t.Fatal("expected inline warning")
			}
			exit()
			if m.top() == form || m.blinking != nil || (action == "x") != (len(m.stack) == 1) {
				t.Fatal("repeat did not exit")
			}
		})
	}
}
func TestRequiredFieldBlink(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(96, 24)
	m := classic{}
	m.stack = []*column{m.syncMenu(profile.Config{}, "peer")}
	m.open()
	m.shift = 0
	m.open()
	if m.blinking == nil || m.lastError != nil {
		t.Fatal("missing field blink")
	}
	for _, elapsed := range []time.Duration{0, blinkTime} {
		m.blinkAt = time.Now().Add(-elapsed)
		m.draw(s)
		r, _, _, _ := s.GetContent(47, 11)
		if (r == ' ') != (elapsed == 0) {
			t.Fatalf("blink at %v: %q", elapsed, r)
		}
	}
	m.back()
	m.key(tcell.NewEventKey(tcell.KeyRune, 'Я', 0))
	if m.blinking != nil || m.warned != nil {
		t.Fatal("typing should stop blinking")
	}
}

func TestRemovalConfirmationDisplay(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(96, 24)
	m := classic{}
	c := m.groupFolders(profile.Config{}, "peer", "id", profile.SyncGroup{})
	m.stack = []*column{c}
	c.pos = c.nav + 1
	row := func() string {
		m.draw(s)
		var text strings.Builder
		for x := range 96 {
			r, _, _, _ := s.GetContent(x, 11)
			text.WriteRune(r)
		}
		return text.String()
	}
	initial := row()
	if !strings.Contains(initial, "−") {
		t.Fatal(initial)
	}
	m.open()
	if got := row(); !strings.Contains(got, "Удалить навсегда") || m.busy {
		t.Fatal(got)
	}
	m.move(1)
	m.move(-1)
	if got := row(); got != initial {
		t.Fatal(got)
	}
}

func TestRequiredPathAndRuleBlink(t *testing.T) {
	root := &column{items: []entry{{name: "+"}}}
	m := classic{stack: []*column{root}}
	m.startBrowser(t.TempDir(), profile.FolderScope{}, func(string) { t.Fatal("empty path submitted") })
	m.top().browser.input()
	input := m.top()
	m.open()
	if m.top() != input || m.blinking != &input.items[0] || m.lastError != nil {
		t.Fatal("missing path warning")
	}
	input.pos = input.nav + 1
	m.open()
	if m.top() != input {
		t.Fatal("first close discarded path")
	}
	m.open()
	if m.top() != root {
		t.Fatal("second close did not cancel picker")
	}
	rules := m.rulesMenu("@", nil, nil, nil)
	m.push(rules)
	rules.pos = rules.nav
	m.open()
	form := m.top()
	m.move(1)
	m.open()
	if m.top() != form || m.blinking != &form.items[0] || m.lastError != nil || m.busy {
		t.Fatal("missing rule warning")
	}
}

func TestDaemonFeedbackStaysInsideMenus(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(96, 32)
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.updateStatus(readStatus(m.home, true))
	m.focusChild("Настройки")
	m.open()
	m.shift = 0
	frame := func() string {
		m.draw(s)
		var text strings.Builder
		for y := range 32 {
			for x := range 96 {
				r, _, _, _ := s.GetContent(x, y)
				text.WriteRune(r)
			}
		}
		return text.String()
	}
	before := frame()
	m.serviceDone = make(chan serviceResult)
	m.applyStatus(false)
	if frame() != before {
		t.Fatal("waiting changed the menu screen")
	}
	m.finishService(serviceResult{status: readStatus(m.home, true), err: profile.ErrBusy})
	if frame() != before {
		t.Fatal("failed start changed the menu screen")
	}
	m.finish(menuResult{args: []string{"logs"}})
	m.open()
	m.shift = 0
	if !strings.Contains(frame(), profile.ErrBusy.Error()) {
		t.Fatal("error missing from log details")
	}
}
