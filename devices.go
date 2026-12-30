package main

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

func defaultDeviceName() string {
	host, _ := os.Hostname()
	return clean(strings.TrimSuffix(host, ".local"))
}

func learnDeviceName(home, peer, name string) {
	name = strings.TrimSpace(name)
	if name == "" || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return
	}
	lock, err := profileLock(home, "config.lock")
	if err != nil {
		return
	}
	defer lock.Close()
	c, err := load(home)
	if err != nil || c.Names[peer] == name {
		return
	}
	if c.setName(peer, name) == nil {
		_ = save(home, c)
	}
}

func (c *config) setName(d, label string) error {
	if label == "" || clean(label) != label || len([]rune(label)) > 64 {
		return errors.New("Проверьте имя устройства")
	}
	if c.Names == nil {
		c.Names = map[string]string{}
	}
	c.Names[d] = label
	return nil
}

func saveName(home, addr, old, label string) error {
	lock, err := profileLock(home, "config.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	cfg, err := load(home)
	if err != nil {
		return err
	}
	if cfg.Names[addr] != old {
		return errors.New("Имя уже изменилось")
	}
	if label == "" {
		delete(cfg.Names, addr)
	} else if err := cfg.setName(addr, label); err != nil {
		return err
	}
	return save(home, cfg)
}

func (m *classic) selfCard(addr, stored string) *column {
	card := &column{apart: 1}
	fallback := defaultDeviceName()
	display := func() string {
		if stored != "" {
			return stored
		}
		return fallback
	}
	value := display()

	card.items = append(card.items, entry{name: "Имя", field: &value, leave: func() {
		if value == display() {
			return
		}
		next := strings.TrimSpace(value)
		if err := saveName(m.home, addr, stored, next); err != nil {
			m.notice = err.Error()
		} else {
			stored = next
		}
		value = display()
	}})
	m.copyRow(card, addr, addr)
	return card
}

func (c config) filters() map[string]map[string][]string {
	out := make(map[string]map[string][]string)
	for name, s := range c.Shares {
		if len(s.PeerExclude) > 0 {
			out[name] = s.PeerExclude
		}
	}
	return out
}

func (c config) shared() map[string][]string {
	out := make(map[string][]string, len(c.Shares))
	for name, s := range c.Shares {
		out[name] = s.Devices
	}
	return out
}

// The caller owns access.lock and session.lock until the config and device
// list have both been saved. Re-linking never restores old grants.
func editDevice(ctx context.Context, home string, n *y.Node, a []string) error {
	if len(a) < 2 {
		return usage("device")
	}
	addr, err := netip.ParseAddr(a[1])
	if err != nil || addr.Zone() != "" || !netip.MustParsePrefix("200::/8").Contains(addr) || addr.String() == n.Address() {
		return errors.New("Проверьте адрес другого устройства")
	}
	d := addr.String()
	linked := slices.Contains(n.Devices(), d)
	lock, err := waitLock(ctx, home, "config.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	c, err := load(home)
	if err != nil {
		return err
	}
	switch a[0] {
	case "add", "remove":
		if len(a) != 2 {
			return usage("device")
		}
		if a[0] == "add" && linked {
			return nil
		}
		delete(c.Groups, d)
		delete(c.Names, d)
		for name, s := range c.Shares {
			delete(s.Groups, d)
			delete(s.PeerExclude, d)
			s.Devices = slices.DeleteFunc(s.Devices, func(p string) bool { return p == d })
			c.Shares[name] = s
		}
		if err = save(home, c); err != nil {
			return err
		}
		if a[0] == "add" {
			return n.Add(d)
		}
		return n.Remove(d)
	case "exclude", "unexclude", "replace-exclusion":
		replace := a[0] == "replace-exclusion"
		if !linked || (replace && len(a) != 6) || (!replace && (len(a) < 4 || len(a) > 5)) {
			return usage("device")
		}
		s, ok := c.Shares[a[2]]
		if !ok || !slices.Contains(s.Devices, d) || len(a) >= 5 && a[4] != s.Path {
			return errors.New("Папка не подключена")
		}
		p, err := rulePath(a[3])
		if err != nil {
			return err
		}
		if s.PeerExclude == nil {
			s.PeerExclude = map[string][]string{}
		}
		paths := s.PeerExclude[d]
		if replace {
			i := slices.Index(paths, a[5])
			if i < 0 {
				return errors.New("Исключение уже изменено")
			}
			if paths[i] == p {
				return nil
			}
			if slices.Contains(paths, p) {
				return errors.New("Путь уже исключён")
			}
			paths[i] = p
		} else {
			paths = slices.DeleteFunc(paths, func(v string) bool { return v == p })
			if a[0] == "exclude" {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			delete(s.PeerExclude, d)
		} else {
			s.PeerExclude[d] = paths
		}
		c.Shares[a[2]] = s
		return save(home, c)
	case "repath":
		if !linked || len(a) < 7 {
			return usage("device")
		}
		id := a[2]
		s, ok := c.Shares[id]
		if !ok || s.groupFor(d) != a[3] || s.Path != a[4] || !slices.Contains(s.Devices, d) || !slices.Equal(s.Devices, a[6:]) {
			return errors.New("Папка или список устройств изменились")
		}
		next, err := canonical(a[5])
		if err != nil {
			return err
		}
		next, err = c.folderScope(home, d, id, filepath.Base(s.Path)).prepare(next)
		if err != nil {
			return err
		}
		if next == s.Path {
			return nil
		}
		if inside(s.Path, next) || inside(next, s.Path) {
			return errors.New("Выберите папку, не пересекающуюся с прежней")
		}
		s.Path = next
		c.Shares[id] = s
		if err := c.validate(home); err != nil {
			return err
		}
		return saveRelocatedFolder(home, n, c, id)
	case "remove-group":
		if !linked || len(a) != 3 {
			return usage("device")
		}
		groups := c.groupsFor(d)
		g, ok := groups[a[2]]
		if !ok || g.Deleted {
			return errors.New("Синхронизация уже удалена")
		}
		c.detachGroup(d, a[2])
		groups[a[2]] = syncGroup{Deleted: true}
		c.putGroups(d, groups)
		return save(home, c)
	case "bind":
		if len(a) != 6 || !linked {
			return usage("device")
		}
		old, exists := c.Shares[a[2]]
		if err := c.bindFolder(home, d, a[3], a[2], a[4], a[5]); err != nil {
			return err
		}
		if exists && old.Path != c.Shares[a[2]].Path {
			return saveRelocatedFolder(home, n, c, a[2])
		}
		return save(home, c)
	case "share":
		if len(a) != 4 || !linked {
			return usage("device")
		}
		if err := c.edit("share", a[2:]); err != nil {
			return err
		}
		if err := c.validate(home); err != nil {
			return err
		}
		s := c.Shares[a[2]]
		c.grantDefault(d, n.Address(), &s)
		s.Devices = []string{d}
		c.Shares[a[2]] = s
		return save(home, c)
	case "allow", "deny":
		if !linked {
			return errors.New("Устройство не связано")
		}
		if len(a) < 3 || len(a) > 4 {
			return usage("device")
		}
		s, ok := c.Shares[a[2]]
		if !ok || len(a) == 4 && a[3] != s.Path {
			return errors.New("Папка изменилась")
		}
		s.Devices = slices.DeleteFunc(s.Devices, func(p string) bool { return p == d })
		if a[0] == "deny" {
			delete(s.Groups, d)
		}
		if a[0] == "allow" {
			c.grantDefault(d, n.Address(), &s)
			s.Devices = append(s.Devices, d)
			slices.Sort(s.Devices)
		}
		c.Shares[a[2]] = s
		return save(home, c)
	}
	return usage("device")
}

func (m *classic) devicesMenu(c *column, cfg config, snapshot *diagnostics) {
	peers, err := y.SavedDevices(filepath.Join(m.home, "state"))
	if err != nil {
		c.add("Ошибка списка устройств", nil, func() { m.message(err.Error()) })
	}
	if len(peers) > 0 {
		c.apart = 1
	}
	for _, addr := range peers {
		card, details := new(column), new(column)
		m.copyRow(details, addr, addr)
		m.sub(card, "Адрес", details)
		card.items = append(card.items, entry{name: "Синхронизация", key: "sync", child: m.syncMenu(cfg, addr)})
		remove := deleteItem(func() { m.execute([]string{"device", "remove", addr}) })
		label := cfg.Names[addr]
		if label == "" {
			label = addr
		}
		m.navigation(card, false, remove)
		c.add(clean(label), card, nil)
		item := &c.items[len(c.items)-1]
		item.key = "peer:" + addr
		item.showConnection(snapshot)
	}
	add := new(column)
	var raw string
	add.items = append(add.items, entry{name: "Адрес", field: &raw, valid: required, run: func() {
		if m.checkFields(add) {
			m.execute([]string{"device", "add", strings.TrimSpace(raw)})
		}
	}})
	m.navigation(add, false)
	m.navigation(c, false, entry{name: "+", tone: [3]int{40, 200, 70}, child: add})
}

func saveRelocatedFolder(home string, n *y.Node, c config, id string) error {
	s := c.Shares[id]
	opts, err := s.options(5*time.Second, c.Rules, nil)
	if err != nil {
		return err
	}
	// Adopt exactly once while the daemon has yielded its index. A missing
	// mount on a later start must still be treated as unavailable.
	opts.Adopt = true
	f, err := folder.Share(n, id, s.Path, opts)
	if err != nil {
		return err
	}
	return errors.Join(save(home, c), f.Close())
}
