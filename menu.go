package main

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
)

func (m *classic) execute(args []string) {
	if args[0] != "daemon" && args[0] != "logs" && args[0] != "finder" && args[0] != "autostart" && args[0] != "init" {
		if on, _ := running(m.home); on {
			m.message("Сначала остановите демон")
			return
		}
	}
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
	c := new(column)
	values := make([]string, len(fields))
	for i, label := range fields {
		e := entry{name: label, field: &values[i]}
		if label == "Ветка" {
			e.name = "Ветка · вся папка"
		}
		if label == "Каталог" {
			e.key = "directory"
			e.name = "Выбрать папку  >"
		}
		c.items = append(c.items, e)
	}
	submit := "Применить"
	if args[0] == "share" {
		submit = "Добавить папку"
	}
	if args[0] == "device" {
		submit = "Доверять · все папки"
	}
	c.add(submit, nil, func() {
		cmd := slices.Clone(args)
		for i, v := range values {
			if fields[i] == "Ветка" && v == "" {
				continue
			}
			if strings.TrimSpace(v) == "" {
				for j, item := range c.items {
					if item.field == &values[i] {
						c.pos = j
						break
					}
				}
				return
			}
			if fields[i] == "Каталог" {
				path, err := inputPath(v)
				if err != nil {
					m.message(err.Error())
					return
				}
				v = path
			} else {
				v = strings.TrimSpace(v)
			}
			cmd = append(cmd, v)
		}
		m.execute(cmd)
	})
	m.sub(parent, title, c)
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
		m.folderMenu(folders, name, cfg.Shares[name])
	}
	m.form(folders, "Добавить папку", []string{"share"}, "Имя", "Каталог", "Ветка")
	if len(cfg.Shares) > 0 {
		m.command(folders, "Состояние", "status")
		m.command(folders, "Конфликты", "conflicts")
	}
	if runtime.GOOS == "darwin" {
		m.toggle(folders, "Значки Finder", "finder")
	}
	m.sub(root, "Папки", folders)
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
	m.form(devices, "Добавить устройство", []string{"device", "add"}, "IPv6")
	m.sub(root, "Устройства", devices)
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
	root.add("Обзор", nil, func() { m.message(overview(m.home)) })
	m.navigation(root, true)
}
func (m *classic) folderMenu(parent *column, name string, s share) {
	c := new(column)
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
	for _, p := range [][2]string{{"auto", "Автоматически"}, {"ask", "Спрашивать"}, {"both", "Сохранить обе"}, {"newest", "Самая новая"}} {
		m.command(policies, p[1], "policy", name, p[0])
		if p[0] == s.Policy {
			policies.pos = len(policies.items) - 1
			policies.items[policies.pos].indicator(true, nil)
		}
	}
	m.sub(c, "При конфликте", policies)
	m.sub(parent, name, c)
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
	if r.args[0] == "init" || r.args[0] == "share" {
		for i, e := range m.top().items {
			if e.name == "Папки" {
				m.top().pos = i
				m.push(e.child)
				break
			}
		}
		if r.args[0] == "share" {
			for i, e := range m.top().items {
				if e.name == r.args[1] {
					m.top().pos = i
					break
				}
			}
		}
		return
	}
	for _, prev := range old {
		if prev.current().field != nil {
			break
		}
		c := m.top()
		i := slices.IndexFunc(c.items, func(e entry) bool { return e.name == prev.current().name })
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
	d.minWidth = len([]rune("Перезапустить"))
	d.items = nil
	d.pos = 0

	if on {
		m.command(d, "Остановить", "daemon", "stop")
		m.command(d, "Перезапустить", "daemon", "restart")
	} else {
		m.command(d, "Запустить", "daemon", "start")
	}
	m.toggle(d, "Автозапуск", "autostart")
	m.command(d, "Журналы", "logs")
}
