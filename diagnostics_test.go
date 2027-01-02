package main

import (
	"github.com/gdamore/tcell/v2"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticPeers(t *testing.T) {
	if got := activePeers([]core.PeerInfo{{Up: true}, {Key: []byte{1}}, {Up: true, Key: []byte{2}}}); got != 1 {
		t.Fatal(got)
	}
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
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
		e.showConnection(readDiagnostics(home, true))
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
	if err := initHome(m.home); err != nil {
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
	lock, err := daemonLock(m.home)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := os.WriteFile(filepath.Join(m.home, "daemon.ready"), []byte("test-worker"), 0600); err != nil {
		t.Fatal(err)
	}
	m.finish(menuResult{args: []string{"daemon", "start"}})
	for _, tc := range []struct {
		count int
		label string
	}{{0, "● Пиры: 0"}, {3, "● Пиры: 3"}, {1, "● Пиры: 1"}} {
		stop := reportPeers(m.home, func() int { return tc.count }, func() []string { return nil })
		m.refreshStatus(false)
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
