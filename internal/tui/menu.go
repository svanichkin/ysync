package tui

import (
	"fmt"
	"maps"
	"net/netip"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/svanichkin/yggsync/folder"
	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func (m *classic) execute(args []string) {
	ctx, home := m.ctx, m.home
	if isServiceCommand(args[0]) {
		key := args[0]
		if key == "daemon" && len(args) > 1 {
			key = "daemon-" + args[1]
		}
		m.startService(key, func() menuResult { return runMenu(ctx, home, args) })
		return
	}
	m.busy = true
	done := m.done
	go func() { done <- runMenu(ctx, home, args) }()
}

type serviceResult struct {
	err    error
	status serviceStatus
}

// Service control can wait for both shutdown and startup. Give it a separate
// channel that survives foreground commands and rebuilding the menu.
func (m *classic) startService(key string, run func() menuResult) {
	if m.serviceDone != nil {
		return
	}
	done := make(chan serviceResult, 1)
	m.serviceDone = done
	m.serviceKey = key
	m.serviceFailedUntil = time.Time{}
	m.statusDone = nil // ignore a poll started before this command
	m.applyStatus(false)
	home := m.home
	go func() {
		result := run()
		if result.err != nil && result.text != "" {
			result.err = fmt.Errorf("%s", result.text)
		}
		done <- serviceResult{err: result.err, status: readStatus(home, true)}
	}()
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
		if key == "autostart" {
			ctx, home := m.ctx, m.home
			m.startService(key, func() menuResult {
				on, err := daemon.Autostart(home, "status")
				if err != nil {
					return menuResult{err: err}
				}
				op := "enable"
				if on {
					op = "disable"
				}
				return runMenu(ctx, home, []string{key, op})
			})
			return
		}
		on, err := engine.FinderSetting(m.home, "status")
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
	key, keyErr := profile.ReadKey(m.home)
	if keyErr != nil {
		m.command(root, tr("CreateProfile"), "init")
		m.navigation(root, true)
		return
	}
	cfg, err := profile.Load(m.home)
	if err != nil {
		root.add(tr("ConfigError"), nil, func() { m.message(err.Error()) })
	}
	if m.serviceDone == nil && m.statusDone == nil {
		m.status = readStatus(m.home, true)
	}
	on, snapshot := m.status.on, m.status.diag
	perFolder := new(column)
	for _, name := range slices.Sorted(maps.Keys(cfg.Shares)) {
		m.folderRules(perFolder, name, cfg.Shares[name], cfg.Rules)
	}
	devices := new(column)
	self := profile.Address(key)
	m.sub(devices, tr("MyAddress"), m.selfCard(self, cfg.Names[self]))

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
func (m *classic) folderRules(perFolder *column, name string, s profile.Share, general folder.Rules) {
	policies := new(column)
	local := s.LocalRules()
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

func (m *classic) finishService(r serviceResult) {
	m.serviceDone = nil
	if r.err != nil {
		m.recordError(r.err)
		m.serviceFailedUntil = time.Now().Add(3 * time.Second)
	}
	m.updateStatus(r.status)
}

func (m *classic) finish(r menuResult) {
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
		if m.lastError != nil {
			idx := 0
			for idx < len(r.logs) && r.logs[idx].at.After(m.lastError.at) {
				idx++
			}
			r.logs = slices.Insert(r.logs, idx, *m.lastError)
		}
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
			label := name + "/" + profile.Clean(path)
			if len(r.args) == 2 {
				if name != r.args[1] {
					continue
				}
				label = profile.Clean(path)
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
	case "finder":
		m.applyStatus(true)
		return
	}
	// Restore existing ancestor menus only. A submitted form must not be reused.
	old := m.stack
	m.init()
	m.applyStatus(true)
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
		d.items = append(d.items, entry{key: "daemon-" + action, name: title, icon: icon, run: func() { m.execute([]string{"daemon", action}) }})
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
	d.items[len(d.items)-1].key = "daemon-logs"
}
