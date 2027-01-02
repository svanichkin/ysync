package tui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestAccessNoticeAboveMenu(t *testing.T) {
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
	m.focusChild(tr("Settings"))
	m.open()
	m.shift = 0
	panel := m.top()
	const dir = "/Users/mtslink/Downloads/9p2000"
	m.updateStatus(serviceStatus{on: true, waiting: true, diag: &engine.Diagnostics{Peers: 3, DeniedFolder: dir}})
	depth, count, pos := len(m.stack), len(panel.items), panel.pos
	frame := func() []string {
		m.draw(s)
		w, h := s.Size()
		rows := make([]string, h)
		for y := range h {
			var b strings.Builder
			for x := range w {
				r, _, _, _ := s.GetContent(x, y)
				b.WriteRune(r)
			}
			rows[y] = b.String()
		}
		return rows
	}
	find := func(rows []string, label string) int {
		for y, r := range rows {
			if strings.Contains(r, label) {
				return y
			}
		}
		return -1
	}
	rows := frame()
	title := find(rows, tr("FolderPermission"))
	path := find(rows, dir)
	if title < 0 || path != title+1 || path >= find(rows, tr("Stop")) {
		t.Fatal(strings.Join(rows, "\n"))
	}
	for _, h := range m.hits {
		if h.row >= title-1 && h.row <= path+1 {
			t.Fatal("notice has a click target", h)
		}
	}
	m.mouse(tcell.NewEventMouse(48, path, tcell.Button1, 0))
	if m.top() != panel || len(m.stack) != depth || len(panel.items) != count || panel.pos != pos {
		t.Fatal("notice changed navigation")
	}
	m.move(1)
	if find(frame(), dir) != path || panel.current().name != tr("Restart") {
		t.Fatal("notice moved or intercepted selection")
	}
	s.SetSize(42, 15)
	panel.pos = len(panel.items) - 1
	rows = frame()
	if find(rows, dir) < 0 || find(rows, dir) >= find(rows, " x ") {
		t.Fatal(strings.Join(rows, "\n"))
	}
	m.updateStatus(serviceStatus{on: true})
	if find(frame(), dir) >= 0 || m.top() != panel || panel.pos != len(panel.items)-1 {
		t.Fatal("recovery changed selection or left stale notice")
	}
}

func TestAccessNoticeLayout(t *testing.T) {
	field := "editing"
	c := &column{items: []entry{{field: &field}}}
	m := classic{stack: []*column{c}, status: serviceStatus{waiting: true, diag: &engine.Diagnostics{DeniedFolder: strings.Repeat("/long", 30) + "/9p2000"}}}
	if m.accessLines(80, 24) != nil {
		t.Fatal("interrupted editor")
	}
	c.items[0].field = nil
	if m.accessLines(40, 9) != nil {
		t.Fatal("insufficient height")
	}
	lines := m.accessLines(42, 13)
	if !strings.HasSuffix(strings.Join(lines, ""), "/9p2000") || len(lines) > 3 {
		t.Fatal(lines)
	}
}
