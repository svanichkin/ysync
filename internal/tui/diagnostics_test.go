package tui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func TestDiagnosticPeers(t *testing.T) {
	if got := engine.ActivePeers([]core.PeerInfo{{Up: true}, {Key: []byte{1}}, {Up: true, Key: []byte{2}}}); got != 1 {
		t.Fatal(got)
	}
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.focusChild("Настройки")
	if m.top().nav != 3 || m.top().items[1].rightIcon() != "" || m.top().items[1].label() != "● Пиры: —" {
		t.Fatal(m.top().items)
	}
}
func awaitPeerCount(t *testing.T, home, label string, tone [3]int) {
	t.Helper()
	e := entry{key: "peers"}
	deadline := time.Now().Add(6 * time.Second)
	for {
		e.showConnection(daemon.ReadDiagnostics(home, true))
		if e.label() == label && e.tone == tone {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("wanted %q, got %q %v", label, e.label(), e.tone)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestPeerRefreshWhileDaemonMenuOpen(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.focusChild("Настройки")
	settings := m.top()
	m.focusChild("Демон")
	panel := m.top()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 30)
	m.shift = 0
	lock, err := daemon.Lock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := os.WriteFile(filepath.Join(m.home, "daemon.ready"), []byte("test-worker"), 0600); err != nil {
		t.Fatal(err)
	}
	m.finishService(serviceResult{status: readStatus(m.home, true)})
	for _, tc := range []struct {
		count int
		label string
	}{{0, "● Пиры: 0"}, {3, "● Пиры: 3"}, {1, "● Пиры: 1"}} {
		stop := engine.ReportPeers(m.home, func() int { return tc.count }, func() []string { return nil })
		m.updateStatus(readStatus(m.home, false))
		stop()
		m.draw(screen)
		cells, _, _ := screen.GetContents()
		var visible strings.Builder
		for _, cell := range cells {
			visible.WriteString(string(cell.Runes))
		}
		if !strings.Contains(visible.String(), tc.label) {
			t.Fatalf("missing %q on screen", tc.label)
		}
		if got := settings.items[1].label(); got != tc.label || m.top() != panel || panel.items[0].name != "Остановить" {
			t.Fatalf("peers %q, action %q", got, panel.items[0].name)
		}
	}
}

func TestServiceWaitLeavesMenuInteractive(t *testing.T) {
	for _, action := range []string{"start", "restart"} {
		t.Run(action, func(t *testing.T) {
			m := classic{home: t.TempDir(), ctx: t.Context()}
			if err := profile.InitHome(m.home); err != nil {
				t.Fatal(err)
			}
			if action == "restart" {
				lock, err := daemon.Lock(m.home)
				if err != nil {
					t.Fatal(err)
				}
				defer lock.Close()
			}
			m.init()
			m.focusChild(tr("Settings"))
			m.open()
			panel := m.top()
			if action == "restart" {
				m.move(1)
			}
			gate := make(chan struct{})
			release := sync.OnceFunc(func() { close(gate) })
			defer release()
			m.startService("daemon-"+action, func() menuResult { <-gate; return menuResult{} })
			pending := m.serviceDone
			if m.busy || pending == nil {
				t.Fatal("service blocked input")
			}
			m.open()
			if m.busy || m.serviceDone != pending {
				t.Fatal("duplicate request")
			}
			m.key(tcell.NewEventKey(tcell.KeyDown, 0, 0))
			if panel.current().key != "autostart" {
				t.Fatal("navigation blocked")
			}
			if action == "start" {
				lock, err := daemon.Lock(m.home)
				if err != nil {
					t.Fatal(err)
				}
				defer lock.Close()
			}
			m.execute([]string{"logs"})
			release()
			select {
			case r := <-pending:
				m.finishService(r)
			case <-time.After(5 * time.Second):
				t.Fatal("control did not return")
			}
			if !m.busy || m.serviceDone != nil || m.top() != panel || panel.current().key != "autostart" || panel.items[0].name != tr("Stop") {
				t.Fatal("service result changed foreground state or selection")
			}
			select {
			case r := <-m.done:
				if r.args[0] != "logs" {
					t.Fatal(r.args)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("foreground result lost")
			}
		})
	}
}

func TestLivePeersDuringInitialScan(t *testing.T) {
	m := classic{home: t.TempDir()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	lock, err := daemon.Lock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	m.init()
	m.focusChild(tr("Settings"))
	check := func(label string, tone [3]int) {
		t.Helper()
		m.updateStatus(readStatus(m.home, false))
		if got := m.top().items; got[0].tone != tone || got[1].label() != label {
			t.Fatalf("daemon=%v peers=%q", got[0].tone, got[1].label())
		}
	}
	check("● Пиры: —", waitingTone)
	ready := filepath.Join(m.home, "daemon.ready")
	if err := os.WriteFile(ready, []byte("waiting:test-worker"), 0600); err != nil {
		t.Fatal(err)
	}
	check("● Пиры: —", waitingTone)
	stop := engine.ReportPeers(m.home, func() int { return 3 }, func() []string { return nil })
	check("● Пиры: 3", waitingTone)
	if err := os.WriteFile(ready, []byte("test-worker"), 0600); err != nil {
		t.Fatal(err)
	}
	check("● Пиры: 3", [3]int{40, 200, 70})
	stop()
	defer engine.ReportPeers(m.home, func() int { return 0 }, func() []string { return nil })()
	check("● Пиры: 0", [3]int{40, 200, 70})
}

func TestAutostartProgressInsideRow(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(96, 32)
	m := classic{home: t.TempDir(), ctx: t.Context()}
	if err := profile.InitHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.updateStatus(readStatus(m.home, true))
	m.focusChild(tr("Settings"))
	m.open()
	m.move(1)
	m.shift = 0
	panel := m.top()
	row := panel.current()
	if row.key != "autostart" || row.mark != "x" {
		t.Fatal(row)
	}
	frame := func() []rune {
		m.draw(s)
		var cells []rune
		for y := range 32 {
			for x := range 96 {
				r, _, _, _ := s.GetContent(x, y)
				cells = append(cells, r)
			}
		}
		return cells
	}
	before := frame()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	m.startService("autostart", func() menuResult { <-gate; return menuResult{err: profile.ErrBusy, text: "login registration refused"} })
	pending := m.serviceDone
	m.open()
	if pending != m.serviceDone || m.busy {
		t.Fatal("repeat click")
	}
	now := time.Unix(1, 0)
	if m.serviceFeedback(row, now).mark == m.serviceFeedback(row, now.Add(serviceFrame)).mark {
		t.Fatal("static spinner")
	}
	check := func(symbols string) {
		t.Helper()
		changed := 0
		for i, r := range frame() {
			if r != before[i] {
				changed++
				if before[i] != 'x' || !strings.ContainsRune(symbols, r) {
					t.Fatalf("unexpected frame change at %d: %q -> %q", i, before[i], r)
				}
			}
		}
		if changed != 1 {
			t.Fatal("expected exactly one changed cell", changed)
		}
	}
	check("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	release()
	select {
	case r := <-pending:
		m.finishService(r)
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
	check("!")
	if m.lastError == nil || m.lastError.text != "login registration refused" || m.top() != panel || panel.current().key != "autostart" {
		t.Fatal("lost error or selection")
	}
	if e := m.serviceFeedback(panel.current(), m.serviceFailedUntil); e.mark != "x" {
		t.Fatal(e.mark)
	}
}

func TestFolderAccessWarning(t *testing.T) {
	m := classic{home: t.TempDir(), ctx: t.Context()}
	if e := profile.InitHome(m.home); e != nil {
		t.Fatal(e)
	}
	m.init()
	m.focusChild(tr("Settings"))
	m.open()
	for _, denied := range []bool{true, false} {
		m.updateStatus(serviceStatus{on: true, waiting: true, diag: &engine.Diagnostics{Peers: 3, DeniedFolder: map[bool]string{true: "docs"}[denied]}})
		found := false
		for _, e := range m.top().items {
			if e.key == "daemon-logs" {
				found = true
				if (e.mark == "!") != denied {
					t.Fatal(e.mark)
				}
			}
		}
		if !found {
			t.Fatal("missing logs")
		}
	}
}
