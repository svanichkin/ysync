package main

import (
	"fmt"
	"maps"
	"net/netip"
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
	key, keyErr := readKey(m.home)
	if keyErr != nil {
		m.command(root, tr("CreateProfile"), "init")
		m.navigation(root, true)
		return
	}
	cfg, err := load(m.home)
	if err != nil {
		root.add(tr("ConfigError"), nil, func() { m.message(err.Error()) })
	}
	on, _ := running(m.home)
	perFolder := new(column)
	for _, name := range slices.Sorted(maps.Keys(cfg.Shares)) {
		m.folderRules(perFolder, name, cfg.Shares[name], cfg.Rules)
	}
	devices := new(column)
	self := address(key)
	m.sub(devices, tr("MyAddress"), m.selfCard(self, cfg.Names[self]))
	snapshot := readDiagnostics(m.home, on)
	m.groups = cfg.Groups
	m.devicesMenu(devices, cfg, snapshot)
	root.add(tr("Devices"), devices, nil)
	settings := new(column)
	d := new(column)
	m.daemonItems(d, on)
	m.sub(settings, tr("Daemon"), d)
	settings.items[len(settings.items)-1].key = "daemon"
	peers := entry{key: "peers"}
	peers.showConnection(snapshot)
	settings.items = append(settings.items, peers)
	settings.add(tr("Conflicts"), m.rulesMenu("@", cfg.Rules, nil, perFolder), nil)
	m.sub(root, tr("Settings"), settings)
	if len(cfg.Shares) > 0 {
		m.command(root, tr("Conflicts"), "conflicts")
	} else {
		root.add(tr("Conflicts"), nil, func() { m.message(tr("NoConflicts")) })
	}
	root.items[len(root.items)-1].icon = ">"
	m.navigation(root, true)
}
func (m *classic) folderRules(perFolder *column, name string, s share, general folder.Rules) {
	policies := new(column)
	local := s.localRules()
	m.command(policies, tr("GeneralRules"), "policy", name, "auto")
	if len(local) == 0 {
		policies.items[0].indicator(true, nil)
	} else {
		policies.items[0].confirm = "✓"
	}
	own := m.rulesMenu(name, general, local, nil)
	policies.add(tr("CustomRules"), own, nil)
	if len(local) > 0 {
		policies.items[1].indicator(true, nil)
		policies.pos = 1
	}
	m.sub(perFolder, filepath.Base(s.Path), policies)
	perFolder.items[len(perFolder.items)-1].key = "share:" + name
}

func (m *classic) focusChild(label string) {
	c := m.top()
	for i, e := range c.items {
		if e.name == label && e.child != nil {
			c.pos = i
			m.stack = append(m.stack, e.child)
			return
		}
	}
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
	case "changes":
		m.showChanges(r.changes)
		return
	case "archive":
		m.showArchive(r.archive)
		return
	case "logs":
		m.showLogs(r.logs)
		return
	case "status":
		if r.text == "" {
			r.text = tr("NoEntries")
		}
		m.message(r.text)
		return
	case "resolve":
		list := m.stack[len(m.stack)-2]
		m.stack = m.stack[:len(m.stack)-2]
		m.execute(list.conflictQuery)
		return
	case "conflicts":
		if r.text == "" {
			m.message(tr("NoConflicts"))
			return
		}
		c := &column{conflictQuery: r.args}
		for _, line := range strings.Split(r.text, "\n") {
			var name, id, path, earlier string
			if _, err := fmt.Sscanf(line, "%s %s %q earlier=%q", &name, &id, &path, &earlier); err != nil {
				m.message(r.text)
				return
			}
			label := name + "/" + clean(path)
			if len(r.args) == 2 {
				if name != r.args[1] {
					continue
				}
				label = clean(path)
			}
			choice := new(column)
			choice.add(tr("ShowPaths"), nil, func() { m.message(path + "\n" + earlier) })
			for _, a := range [][2]string{{"both", tr("KeepBoth")}, {"earlier", tr("KeepEarlier")}, {"later", tr("KeepNewer")}} {
				m.command(choice, a[1], "resolve", name, id, a[0])
			}
			m.sub(c, label, choice)
		}
		if len(c.items) == 0 {
			m.message(tr("NoConflicts"))
			return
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
	if r.args[0] == "init" {
		m.focusChild(tr("Devices"))
		m.top().pos = m.top().nav
		return
	}
	for _, prev := range old {
		if prev.current().field != nil {
			break
		}
		c := m.top()
		if r.args[0] == "newgroup" && prev.current().key == "new-group" {
			for i, e := range c.items {
				if e.key == "group:"+r.args[1] {
					c.pos = i
					m.stack = append(m.stack, e.child)
					return
				}
			}
			return
		}
		if r.args[0] == "device" && r.args[1] == "bind" && (prev.current().key == "new-folder" || prev.current().key == "share:"+r.args[3]) {
			c.pos = max(0, slices.IndexFunc(c.items, func(e entry) bool { return e.key == "share:"+r.args[3] }))
			return
		}
		if r.args[0] == "device" && r.args[1] == "add" && prev.current().name == "+" && prev.current().key == "" {
			addr, _ := netip.ParseAddr(r.args[2])
			for j, e := range c.items {
				if e.key == "peer:"+addr.String() && e.child != nil {
					c.pos = j
					m.push(e.child)
					return
				}
			}
			return
		}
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
		if c.items[i].child == nil || slices.ContainsFunc(c.items[i].child.items, func(e entry) bool { return e.field != nil && e.leave == nil }) {
			break
		}
		m.stack = append(m.stack, c.items[i].child)
	}
}

func (m *classic) daemonItems(d *column, on bool) {
	d.minWidth = len([]rune(tr("Restart"))) + 2
	d.items = nil
	d.pos = 0

	button := func(title, icon, action string) {
		d.items = append(d.items, entry{name: title, icon: icon, run: func() { m.execute([]string{"daemon", action}) }})
	}
	if on {
		button(tr("Stop"), "■", "stop")
		button(tr("Restart"), "↻", "restart")
	} else {
		button(tr("Start"), "▶", "start")
	}
	m.toggle(d, tr("Autostart"), "autostart")
	if runtime.GOOS == "darwin" {
		m.toggle(d, tr("Finder"), "finder")
	}
	m.command(d, tr("Logs"), "logs")
}
