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
	m.init()
	key := func(k tcell.Key) { m.key(tcell.NewEventKey(k, 0, 0)) }
	s.SetSize(96, 24)
	m.draw(s, "ysync")
	for i, e := range m.top().items {
		if e.name == "Демон" {
			m.top().pos = i
		}
	}
	key(tcell.KeyRight)
	m.shift = 0
	m.draw(s, "ysync")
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
	for i, e := range m.top().items {
		if e.name == "Добавить папку" {
			m.top().pos = i
		}
	}
	key(tcell.KeyEnter)
	for _, r := range "vault" {
		m.key(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	key(tcell.KeyTab)
	path := "/Users/Папка с пробелом/📷/q"
	for _, r := range path {
		m.key(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	for _, w := range []int{8, 12, 32, 96} {
		s.SetSize(w, 12)
		m.shift = 0
		m.draw(s, "ysync")
	}
	if m.quit || *m.top().current().field != path {
		t.Fatal("path changed")
	}
	key(tcell.KeyEsc)
	if len(m.stack) != 2 {
		t.Fatal("back")
	}
}
