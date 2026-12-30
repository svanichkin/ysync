package main

import (
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Commands and the terminal use the same CLI validation and profile locking.
type menuAction struct {
	title, cmd string
	fields     []string
}

var actions = []menuAction{
	{"Обзор", "", nil},
	{"Создать профиль", "init", nil},
	{"Запустить", "daemon start", nil},
	{"Остановить", "daemon stop", nil},
	{"Перезапустить", "daemon restart", nil},
	{"Автозапуск", "autostart", nil},
	{"Значки Finder", "finder", nil},
	{"Добавить папку", "share", []string{"Имя", "Каталог", "Ветка"}},
	{"Подписка", "only", []string{"Имя", "Ветка"}},
	{"Включить путь", "include", []string{"Имя", "Путь"}},
	{"Исключить путь", "exclude", []string{"Имя", "Путь"}},
	{"Политика конфликта", "policy", []string{"Имя", "Режим"}},
	{"Устройства", "device list", nil},
	{"Доверять устройству", "device add", []string{"IPv6"}},
	{"Забыть устройство", "device remove", []string{"IPv6"}},
	{"Подключиться", "peer add", []string{"URI"}},
	{"Убрать соседа", "peer remove", []string{"URI"}},
	{"Слушать адрес", "listen add", []string{"URI"}},
	{"Убрать слушатель", "listen remove", []string{"URI"}},
	{"Состояние папок", "status", nil},
	{"Конфликты", "conflicts", nil},
	{"Разрешить конфликт", "resolve", []string{"Имя", "ID", "Ответ"}},
	{"Журналы", "logs", nil},
}

func overview(home string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Профиль\n%s\n\n", home)
	key, e := readKey(home)
	if e != nil {
		return b.String() + "Выберите «Создать профиль».\n" + e.Error()
	}
	fmt.Fprintf(&b, "Мой адрес\n%s\n\n", address(key))
	c, e := load(home)
	if e != nil {
		return b.String() + e.Error()
	}
	fmt.Fprintf(&b, "Папки  ·  %d\n", len(c.Shares))
	for _, k := range slices.Sorted(maps.Keys(c.Shares)) {
		s := c.Shares[k]
		fmt.Fprintf(&b, "%s  /  %s\n%s\n", k, s.Policy, s.Path)
		if len(s.Include) > 0 {
			fmt.Fprintln(&b, "  + "+strings.Join(s.Include, ", "))
		} else {
			fmt.Fprintln(&b, "  + всё")
		}
		if len(s.Exclude) > 0 {
			fmt.Fprintln(&b, "  − "+strings.Join(s.Exclude, ", "))
		}
	}
	fmt.Fprintf(&b, "\nСоседи\n%s\n\nСлушатели\n%s\n", strings.Join(c.Peers, "\n"), strings.Join(c.Listen, "\n"))
	return b.String()
}

type entry struct {
	name      string
	key, mark string
	tone      [3]int
	child     *column
	field     *string
	run       func()
}
type column struct {
	items []entry
	pos   int
	nav   int
}

func (c *column) add(name string, next *column, run func()) {
	c.items = append(c.items, entry{name: name, child: next, run: run})
}
func (c *column) current() entry { return c.items[c.pos] }

type classic struct {
	home       string
	stack      []*column
	hits       []hit
	shift      int
	at         time.Time
	busy, quit bool
	done       chan string
	ctx        context.Context
	cols       int
}

func (m *classic) top() *column { return m.stack[len(m.stack)-1] }
func (m *classic) back() {
	if len(m.stack) > 1 {
		old := m.top()
		m.stack = m.stack[:len(m.stack)-1]
		m.slide(old, -1)
	}
}
func (m *classic) slide(old *column, dir int) {
	m.shift = dir * (old.width(m.cols)/2 + 7 + m.top().width(m.cols)/2)
	m.at = time.Now()
}
func (m *classic) push(c *column) {
	old := m.top()
	m.stack = append(m.stack, c)
	m.slide(old, 1)
}
func (m *classic) open() {
	e := m.top().current()
	switch {
	case e.child != nil:
		m.push(e.child)
	case e.run != nil:
		e.run()
	case e.field != nil:
		m.move(1)
	}
}
func (m *classic) move(d int) {
	c := m.top()
	c.pos = (c.pos + d + len(c.items)) % len(c.items)
}
func (m *classic) message(msg string) {
	c := new(column)
	for _, line := range strings.Split(strings.TrimSpace(msg), "\n") {
		for _, part := range wrap(line, max(4, m.cols-10)) {
			c.add(part, nil, m.back)
		}
	}
	m.navigation(c, false)
	m.push(c)
}
func (m *classic) execute(args []string) {
	m.busy = true
	go func() { m.done <- runMenu(m.ctx, m.home, args) }()
}
func (m *classic) action(a menuAction) entry {
	e := entry{name: a.title, key: a.cmd}
	args := strings.Fields(a.cmd)
	if a.cmd == "" {
		e.run = func() { m.message(overview(m.home)) }
		return e
	}
	if len(a.fields) == 0 && a.cmd != "finder" && a.cmd != "autostart" {
		e.run = func() { m.execute(args) }
		return e
	}
	c := new(column)
	e.child = c
	if len(a.fields) == 0 {
		for _, op := range []string{"enable", "disable"} {
			name := "Включить"
			if op == "disable" {
				name = "Выключить"
			}
			c.add(name, nil, func() { m.execute([]string{a.cmd, op}) })
		}
	} else {
		values := make([]string, len(a.fields))
		for i, name := range a.fields {
			c.items = append(c.items, entry{name: name, field: &values[i]})
		}
		c.add("Применить", nil, func() {
			cmd := slices.Clone(args)
			for i, v := range values {
				if v == "" && a.fields[i] == "Ветка" {
					continue
				}
				if strings.TrimSpace(v) == "" {
					c.pos = i
					return
				}
				cmd = append(cmd, v)
			}
			m.execute(cmd)
		})
	}
	m.navigation(c, false)
	return e
}
func (m *classic) init() {
	root := new(column)
	m.stack = []*column{root}
	m.done = make(chan string, 1)
	groups := map[string]*column{}
	for _, a := range actions {
		if a.cmd == "finder" && runtime.GOOS != "darwin" {
			continue
		}
		group := ""
		switch strings.Split(a.cmd, " ")[0] {
		case "", "init":
			group = "Профиль"
		case "daemon", "autostart", "logs":
			group = "Демон"
		case "share", "only", "include", "exclude", "status", "finder":
			group = "Папки"
		case "peer", "device", "listen":
			group = "Устройства"
		case "policy", "resolve", "conflicts":
			group = "Конфликты"
		}
		c := root
		if group != "" {
			if groups[group] == nil {
				groups[group] = new(column)
				root.add(group, groups[group], nil)
				if group == "Демон" {
					root.items[len(root.items)-1].key = "daemon"
				}
			}
			c = groups[group]
		}
		c.items = append(c.items, m.action(a))
	}
	m.navigation(root, true)
	for _, c := range groups {
		m.navigation(c, false)
	}
}
func (m *classic) key(k *tcell.EventKey) {
	f := m.top().current().field
	switch k.Key() {
	case tcell.KeyCtrlC:
		m.quit = true
	case tcell.KeyUp, tcell.KeyBacktab:
		m.move(-1)
	case tcell.KeyDown, tcell.KeyTab:
		m.move(1)
	case tcell.KeyEsc, tcell.KeyLeft:
		m.back()
	case tcell.KeyRight:
		if f == nil {
			m.open()
		}
	case tcell.KeyEnter:
		m.open()
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if f == nil {
			m.back()
		} else if r := []rune(*f); len(r) > 0 {
			*f = string(r[:len(r)-1])
		}
	case tcell.KeyRune:
		if f != nil {
			*f += string(k.Rune())
		} else if k.Rune() == 'q' || k.Rune() == 'Q' {
			m.quit = true
		}
	}
}

func interfaceUI(ctx context.Context, home string) error {
	s, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err = s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	s.EnableMouse(tcell.MouseButtonEvents)
	s.EnablePaste()
	m := classic{ctx: ctx, home: home}
	m.init()
	events := make(chan tcell.Event, 16)
	stop := make(chan struct{})
	defer close(stop)
	go s.ChannelEvents(events, stop)
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()
	refresh := time.NewTicker(3 * time.Second)
	defer refresh.Stop()
	m.refresh()
	paste := false
	for !m.quit {
		m.draw(s)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg := <-m.done:
			m.busy = false
			m.refresh()
			m.message(msg)
		case <-refresh.C:
			m.refresh()
		case <-tick.C:
			if m.shift == 0 {
				tick.Stop()
			}
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			switch v := ev.(type) {
			case *tcell.EventPaste:
				paste = v.Start()
			case *tcell.EventKey:
				if !m.busy && (!paste || v.Key() == tcell.KeyRune && m.top().current().field != nil) {
					m.key(v)
				}
			case *tcell.EventMouse:
				if !m.busy {
					m.mouse(v)
				}
			case *tcell.EventResize:
				s.Sync()
			}
		}
		if m.shift != 0 {
			tick.Reset(time.Second / 60)
		}
	}
	return nil
}

func (m *classic) navigation(c *column, root bool) {
	c.nav = len(c.items)
	if !root {
		c.add("<", nil, m.back)
	}
	c.add("x", nil, func() { m.quit = true })
	c.items[len(c.items)-1].tone = [3]int{245, 140, 30}
}
func (c *column) slot(i int) int {
	if i >= c.nav {
		return i + 1
	}
	return i
}
func (e *entry) indicator(on bool, err error) {
	e.mark = "●"
	switch {
	case err != nil:
		e.tone = [3]int{128, 128, 128}
	case on:
		e.tone = [3]int{40, 200, 70}
		if e.key != "daemon" {
			e.mark = "✓"
		}
	default:
		e.tone = [3]int{230, 40, 40}
		if e.key != "daemon" {
			e.mark = "x"
		}
	}
}
func (m *classic) refresh() {
	var visit func(*column)
	visit = func(c *column) {
		for i := range c.items {
			e := &c.items[i]
			switch e.key {
			case "daemon":
				e.indicator(running(m.home))
			case "autostart":
				e.indicator(autostart(m.home, "status"))
			case "finder":
				e.indicator(finderSetting(m.home, "status"))
			}
			if e.child != nil {
				visit(e.child)
			}
		}
	}
	visit(m.stack[0])
}
