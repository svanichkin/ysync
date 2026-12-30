package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/svanichkin/yggsync/folder"
)

func (m *classic) execute(args []string) {
	m.busy = true
	go func() { m.done <- runMenu(m.ctx, m.home, args) }()
}
func (m *classic) command(c *column, title string, args ...string) {
	c.add(title, nil, func() { m.execute(args) })
}
func (m *classic) sub(c *column, title string, child *column) {
	m.navigation(child, false)
	c.add(title, child, nil)
}
func (m *classic) form(parent *column, title string, args []string, fields ...string) {
	parent.add(title, m.formColumn(args, fields...), nil)
}
func (m *classic) formColumn(args []string, fields ...string) *column {
	c := new(column)
	values := make([]string, len(fields))
	for i, label := range fields {
		c.items = append(c.items, entry{name: label, field: &values[i]})
	}
	submit := "Применить"
	if args[0] == "device" {
		submit = "Доверять · все папки"
	}
	c.add(submit, nil, func() {
		cmd := slices.Clone(args)
		for i, v := range values {
			v = strings.TrimSpace(v)
			if v == "" {
				c.pos = i
				return
			}
			cmd = append(cmd, v)
		}
		m.execute(cmd)
	})
	m.navigation(c, false)
	return c
}
func (m *classic) toggle(c *column, title, key string) {
	c.add(title, nil, func() {
		setting := autostart
		if key == "finder" {
			setting = finderSetting
		}
		on, err := setting(m.home, "status")
		if err != nil {
			m.message(err.Error())
			return
		}
		op := "enable"
		if on {
			op = "disable"
		}
		m.execute([]string{key, op})
	})
	c.items[len(c.items)-1].key = key
}
func (m *classic) init() {
	root := new(column)
	m.stack = []*column{root}
	m.done = make(chan menuResult, 1)
	if _, err := readKey(m.home); err != nil {
		m.command(root, "Создать профиль", "init")
		m.navigation(root, true)
		return
	}
	cfg, err := load(m.home)
	if err != nil {
		root.add("Ошибка настроек", nil, func() { m.message(err.Error()) })
	}
	d := new(column)
	on, _ := running(m.home)
	m.daemonItems(d, on)
	m.sub(root, "Демон", d)
	root.items[len(root.items)-1].key = "daemon"
	folders := new(column)
	for _, name := range slices.Sorted(maps.Keys(cfg.Shares)) {
		m.folderMenu(folders, name, cfg.Shares[name], cfg.Rules)
	}
	m.navigation(folders, false, entry{name: "+", tone: [3]int{40, 200, 70}, run: m.chooseFolder})
	root.add("Синхронизировать", folders, nil)
	devices := new(column)
	devices.add("Мой адрес", nil, func() {
		key, e := readKey(m.home)
		if e != nil {
			m.message(e.Error())
			return
		}
		m.message(fmt.Sprint(address(key)))
	})
	m.command(devices, "Доверенные", "device", "list")
	addDevice := m.formColumn([]string{"device", "add"}, "Адрес")
	m.navigation(devices, false, entry{name: "+", tone: [3]int{40, 200, 70}, child: addDevice})
	root.add("Устройства", devices, nil)
	net := new(column)
	for _, group := range []struct {
		name, key string
		list      []string
	}{{"Подключения", "peer", cfg.Peers}, {"Входящие", "listen", cfg.Listen}} {
		c := new(column)
		for _, uri := range group.list {
			confirm := new(column)
			m.command(confirm, "Удалить", group.key, "remove", uri)
			m.sub(c, uri, confirm)
		}
		m.form(c, "Добавить", []string{group.key, "add"}, "URI")
		m.sub(net, group.name, c)
	}
	m.sub(root, "Сеть", net)
	settings := new(column)
	m.sub(settings, "Конфликты", m.rulesMenu("@", cfg.Rules, nil))
	m.sub(root, "Настройки", settings)
	summary := new(column)
	summary.add("Профиль", nil, func() { m.message(overview(m.home)) })
	if len(cfg.Shares) > 0 {
		m.command(summary, "Состояние", "status")
		m.command(summary, "Конфликты", "conflicts")
	}
	m.sub(root, "Обзор", summary)
	m.navigation(root, true)
}
func (m *classic) folderMenu(parent *column, name string, s share, general folder.Rules) {
	c := new(column)
	c.add("ID · "+name, nil, func() { m.message(name) })
	c.add(shortPath(s.Path), nil, func() { m.message(s.Path) })
	paths := new(column)
	paths.add("Текущие правила", nil, func() {
		included := strings.Join(s.Include, "\n")
		if included == "" {
			included = "Всё"
		}
		m.message("Включено\n" + included + "\nИсключено\n" + strings.Join(s.Exclude, "\n"))
	})
	m.form(paths, "Только эта ветка", []string{"only", name}, "Путь")
	m.form(paths, "Включить путь", []string{"include", name}, "Путь")
	m.form(paths, "Исключить путь", []string{"exclude", name}, "Путь")
	if len(s.Include) > 0 {
		m.command(paths, "Сбросить включения", "only", name)
	}
	m.sub(c, "Что синхронизировать", paths)
	policies := new(column)
	local := s.localRules()
	m.command(policies, "Общие правила", "policy", name, "auto")
	if len(local) == 0 {
		policies.items[0].indicator(true, nil)
	} else {
		policies.items[0].confirm = "✓"
	}
	own := m.rulesMenu(name, general, local)
	policies.add("Свои правила", own, nil)
	if len(local) > 0 {
		policies.items[1].indicator(true, nil)
		policies.pos = 1
	}
	m.sub(c, "Конфликты", policies)
	m.navigation(c, false, entry{name: "−", tone: [3]int{230, 40, 40}, confirm: "✓", run: func() {
		m.execute([]string{"unshare", name, s.Path})
	}})
	parent.add(filepath.Base(s.Path), c, nil)
	parent.items[len(parent.items)-1].key = "share:" + name
}

func (m *classic) finish(r menuResult) {
	if r.args[0] == "daemon" {
		m.notice = ""
		m.refresh()
		if r.err != nil {
			m.notice = r.err.Error()
		}
		return
	}
	if r.err != nil {
		if r.text == "" {
			r.text = r.err.Error()
		}
		m.message(r.text)
		return
	}
	switch r.args[0] {
	case "status", "logs":
		if r.text == "" {
			r.text = "Нет записей"
		}
		m.message(r.text)
		return
	case "device":
		if r.args[1] == "list" {
			if r.text == "" {
				m.message("Нет доверенных устройств")
				return
			}
			c := new(column)
			for _, addr := range strings.Split(r.text, "\n") {
				confirm := new(column)
				m.command(confirm, "Забыть устройство", "device", "remove", addr)
				m.sub(c, addr, confirm)
			}
			m.navigation(c, false)
			m.push(c)
			return
		}
	case "conflicts":
		if r.text == "" {
			m.message("Нет конфликтов")
			return
		}
		c := new(column)
		for _, line := range strings.Split(r.text, "\n") {
			var name, id, path, earlier string
			if _, err := fmt.Sscanf(line, "%s %s %q earlier=%q", &name, &id, &path, &earlier); err != nil {
				m.message(r.text)
				return
			}
			choice := new(column)
			choice.add("Показать пути", nil, func() { m.message(path + "\n" + earlier) })
			for _, a := range [][2]string{{"both", "Сохранить обе"}, {"earlier", "Оставить раннюю"}, {"later", "Оставить позднюю"}} {
				m.command(choice, a[1], "resolve", name, id, a[0])
			}
			m.sub(c, name+"/"+clean(path), choice)
		}
		m.navigation(c, false)
		m.push(c)
		return
	case "finder", "autostart":
		m.refresh()
		return
	}
	// Restore existing ancestor menus only. A submitted form must not be reused.
	old := m.stack
	m.init()
	m.refresh()
	switch r.args[0] {
	case "init", "share", "unshare":
		for i, e := range m.top().items {
			if e.name != "Синхронизировать" {
				continue
			}
			m.top().pos = i
			if r.args[0] == "init" {
				m.push(e.child)
				return
			}
			m.stack = append(m.stack, e.child)
			if r.args[0] == "unshare" {
				if len(old) > 1 {
					e.child.pos = min(old[1].pos, max(0, e.child.nav-1))
				}
				m.slide(old[len(old)-1], -1)
			} else {
				for j, item := range e.child.items {
					if item.key == "share:"+r.args[1] {
						e.child.pos = j
						break
					}
				}
			}
			return
		}
		return
	}
	for _, prev := range old {
		if prev.current().field != nil {
			break
		}
		c := m.top()
		if r.args[0] == "rule" && prev.current().name == "+" {
			for j, e := range c.items {
				if e.name == r.args[2] {
					c.pos = j
					return
				}
			}
		}
		i := slices.IndexFunc(c.items, func(e entry) bool {
			if prev.current().key != "" {
				return e.key == prev.current().key
			}
			return e.name == prev.current().name
		})
		if i < 0 {
			break
		}
		c.pos = i
		if c.items[i].child == nil || slices.ContainsFunc(c.items[i].child.items, func(e entry) bool { return e.field != nil }) {
			break
		}
		m.stack = append(m.stack, c.items[i].child)
	}
}

func (m *classic) daemonItems(d *column, on bool) {
	d.minWidth = len([]rune("Перезапустить")) + 2
	d.items = nil
	d.pos = 0

	button := func(title, icon, action string) {
		d.items = append(d.items, entry{name: title, icon: icon, run: func() { m.execute([]string{"daemon", action}) }})
	}
	if on {
		button("Остановить", "■", "stop")
		button("Перезапустить", "↻", "restart")
	} else {
		button("Запустить", "▶", "start")
	}
	m.toggle(d, "Автозапуск", "autostart")
	if runtime.GOOS == "darwin" {
		m.toggle(d, "Значки Finder", "finder")
	}
	m.command(d, "Журналы", "logs")
}
