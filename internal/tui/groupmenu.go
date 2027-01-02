package tui

import (
	"cmp"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func (m *classic) syncMenu(cfg profile.Config, peer string) *column {
	list := new(column)
	groups := cfg.GroupsFor(peer)
	maps.DeleteFunc(groups, func(_ string, g profile.SyncGroup) bool { return g.Deleted })
	ids := slices.Sorted(maps.Keys(groups))
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(groups[a].Title, groups[b].Title) })
	for _, id := range ids {
		g := groups[id]
		item := len(list.items)
		folders := m.groupFolders(cfg, peer, id, g)
		title := g.Title
		if id == profile.LegacyGroup && g.Revision == 0 {
			title = tr("Main")
		}
		stored := g.Title
		folders.items[0].field = &title
		folders.items[0].valid = profile.ValidTitle
		folders.items[0].leave = func() {
			title = strings.TrimSpace(title)
			previous := list.items[item].name
			if title == previous {
				return
			}
			if !profile.ValidTitle(title) {
				title = previous
				return
			}
			if err := profile.EditGroup(m.home, peer, id, stored, title); err != nil {
				m.recordError(err)
				title = previous
				return
			}
			stored = title
			list.items[item].name = title
		}
		list.items = append(list.items, entry{name: title, key: "group:" + id, child: folders})
	}
	form := new(column)
	var title string
	create := func() bool {
		if !m.checkFields(form) {
			form.pos = 0
			return false
		}
		id := profile.NewSyncID()
		if err := profile.EditGroup(m.home, peer, id, "", title); err != nil {
			m.recordError(err)
			form.pos = 0
			return false
		}
		m.finish(menuResult{args: []string{"newgroup", id}})
		return m.top().current().key == "new-folder"
	}
	form.items = []entry{{name: tr("Title"), valid: profile.ValidTitle, field: &title, run: func() { create() }}}
	form.discard = func() { title = ""; form.pos = 0 }
	m.groupActions(form, func() {
		if create() {
			m.open()
		}
	}, func() { m.warned = form; m.back() })
	m.navigation(list, false, entry{name: "+", key: "new-group", tone: [3]int{40, 200, 70}, child: form})
	return list
}
func (m *classic) groupFolders(cfg profile.Config, peer, gid string, g profile.SyncGroup) *column {
	folders := &column{pos: 1}
	folders.add(tr("Title"), nil, nil)
	folders.items[0].key = "group-title"
	bind := func(id, offer string) {
		m.chooseFolderFor(cfg.FolderScope(m.home, peer, id, offer), func(dir string) {
			path, err := profile.Canonical(dir)
			if err != nil {
				m.message(err.Error())
				return
			}
			if id == "" {
				for existing, s := range cfg.Shares {
					if s.Path == path {
						id = existing
						break
					}
				}
				if id == "" {
					id = profile.NewSyncID()
				}
			}
			m.execute([]string{"device", "bind", peer, id, gid, path, offer})
		})
	}
	for _, id := range slices.Sorted(maps.Keys(cfg.Shares)) {
		s := cfg.Shares[id]
		if !slices.Contains(s.Devices, peer) || s.GroupFor(peer) != gid {
			continue
		}
		folder := new(column)
		folder.items = append(folder.items, entry{name: profile.Clean(s.Path), key: "folder-path", icon: ">", run: func() {
			m.changeFolderPath(cfg, peer, gid, id, s)
		}})
		history := new(column)
		history.items = append(history.items, entry{name: tr("Journal"), key: "changes", icon: ">", run: func() { m.requestChanges(id, nil) }})
		history.items = append(history.items, entry{name: tr("Archive"), key: "archive", icon: ">", run: func() { m.archiveRequest(id, s.Path, engine.ArchiveAction{}) }})
		m.sub(folder, tr("History"), history)
		folder.items[len(folder.items)-1].key = "history"
		m.navigation(folder, false, deleteItem(func() {
			m.execute([]string{"device", "deny", peer, id, s.Path})
		}))
		item := entry{name: profile.Clean(filepath.Base(s.Path)), key: "share:" + id, child: folder}
		item.indicator(true, nil)
		folders.items = append(folders.items, item)
	}
	for _, id := range slices.Sorted(maps.Keys(g.Offers)) {
		if slices.Contains(cfg.Shares[id].Devices, peer) {
			continue
		}
		label := g.Offers[id]
		folders.items = append(folders.items, entry{name: label, key: "share:" + id, mark: "↓", tone: [3]int{40, 175, 240}, icon: ">", run: func() { bind(id, label) }})
	}
	if len(folders.items) > 1 {
		folders.apart = 1
	}
	m.groupActions(folders, func() { bind("", "") }, func() { m.execute([]string{"device", "remove-group", peer, gid}) })
	return folders
}

func (m *classic) changeFolderPath(cfg profile.Config, peer, gid, id string, s profile.Share) {
	choose := func(dir string) {
		path, err := profile.Canonical(dir)
		if err != nil {
			m.message(err.Error())
			return
		}
		if path == filepath.Dir(s.Path) {
			return
		}
		apply := func() { m.execute(append([]string{"device", "repath", peer, id, gid, s.Path, path}, s.Devices...)) }
		if len(s.Devices) > 1 {
			prompt := new(column)
			prompt.add(tr("ChangeAll"), nil, func() { m.back(); apply() })
			m.navigation(prompt, false)
			m.push(prompt)
			return
		}
		apply()
	}
	parent := filepath.Dir(s.Path)
	m.startBrowser(filepath.Dir(parent), cfg.FolderScope(m.home, peer, id, filepath.Base(s.Path)), choose)
	c := m.top()
	if c.browser == nil {
		return
	}
	for i := range c.items {
		if c.items[i].dir == parent {
			c.pos = i
			c.browser.selectEntry(&c.items[i])
			break
		}
	}
}

func (m *classic) groupActions(c *column, add, remove func()) {
	m.navigation(c, false,
		entry{name: "+", key: "new-folder", tone: [3]int{40, 200, 70}, run: add},
		deleteItem(remove))
}

// Rebuild changed catalogs without taking focus from an editor or picker.
func (m *classic) refreshGroups(cfg profile.Config) {
	if reflect.DeepEqual(m.groups, cfg.Groups) || m.armed != nil || m.busy {
		return
	}
	for _, c := range m.stack {
		if c.discard != nil || c.browser != nil || c.current().field != nil {
			return
		}
	}
	root := m.stack[0]
	for _, row := range root.items {
		if row.name != tr("Devices") || row.child == nil {
			continue
		}
		for _, device := range row.child.items {
			peer, ok := strings.CutPrefix(device.key, "peer:")
			if !ok || reflect.DeepEqual(m.groups[peer], cfg.Groups[peer]) {
				continue
			}
			for i := range device.child.items {
				e := &device.child.items[i]
				if e.key != "sync" {
					continue
				}
				fresh := m.syncMenu(cfg, peer)
				old := e.child
				e.child = fresh
				for level := slices.Index(m.stack, old); level >= 0 && level < len(m.stack); level++ {
					current := m.stack[level].current()
					j := slices.IndexFunc(fresh.items, func(item entry) bool {
						if current.key != "" {
							return item.key == current.key
						}
						return item.name == current.name
					})
					m.stack[level] = fresh
					if j < 0 {
						m.stack = m.stack[:level+1]
						break
					}
					fresh.pos = j
					fresh = fresh.items[j].child
					if fresh == nil {
						m.stack = m.stack[:level+1]
						break
					}
				}
			}
		}
	}
	m.groups = cfg.Groups
}
