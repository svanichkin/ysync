package main

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	y "github.com/svanichkin/yggsync"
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
	// Only fill an empty label. saveName checks again under config.lock.
	if err := saveName(home, peer, "", name); err != nil {
		return
	}
}

func (c *config) setName(d, label string) error {
	if label == "" || clean(label) != label || len([]rune(label)) > 64 {
		return errors.New("Проверьте имя устройства")
	}
	for other, alias := range c.Names {
		if other != d && strings.EqualFold(alias, label) {
			return errors.New("Имя уже занято")
		}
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

func (m *classic) deviceCard(parent *column, addr, stored string, self bool) *column {
	card := &column{apart: 1}
	fallback := ""
	if self {
		fallback = defaultDeviceName()
	}
	display := func() string {
		if stored != "" {
			return stored
		}
		return fallback
	}
	value := display()
	index := len(parent.items)
	card.items = append(card.items, entry{name: "Имя", field: &value, leave: func() {
		if value == display() {
			return
		}
		next := strings.TrimSpace(value)
		if err := saveName(m.home, addr, stored, next); err != nil {
			m.notice = err.Error()
		} else {
			stored = next
			if !self {
				label := stored
				if label == "" {
					label = addr
				}
				parent.items[index].name = label
			}
		}
		value = display()
	}})
	if !self {
		card.items[0].learn = func(name string) {
			if stored == "" && value == "" && name != "" {
				stored = name
				value = name
				parent.items[index].name = name
			}
		}
	}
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
		if len(a) != 2 && !(a[0] == "add" && len(a) == 3) {
			return usage("device")
		}
		if a[0] == "add" {
			if len(a) == 3 {
				label := strings.TrimSpace(a[2])
				if err := c.setName(d, label); err != nil {
					return err
				}
			}
			if linked {
				return save(home, c)
			}
		} else {
			delete(c.Names, d)
		}
		for name, s := range c.Shares {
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
	case "exclude", "unexclude":
		if !linked || len(a) < 4 || len(a) > 5 {
			return usage("device")
		}
		s, ok := c.Shares[a[2]]
		if !ok || !slices.Contains(s.Devices, d) || len(a) == 5 && a[4] != s.Path {
			return errors.New("Папка не подключена")
		}
		p, err := rulePath(a[3])
		if err != nil {
			return err
		}
		if s.PeerExclude == nil {
			s.PeerExclude = map[string][]string{}
		}
		paths := slices.DeleteFunc(s.PeerExclude[d], func(v string) bool { return v == p })
		if a[0] == "exclude" {
			paths = append(paths, p)
		}
		if len(paths) == 0 {
			delete(s.PeerExclude, d)
		} else {
			s.PeerExclude[d] = paths
		}
		c.Shares[a[2]] = s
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
		if a[0] == "allow" {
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
		card := m.deviceCard(c, addr, cfg.Names[addr], false)
		folders, exclude := new(column), new(column)
		for _, name := range slices.Sorted(maps.Keys(cfg.Shares)) {
			s := cfg.Shares[name]
			on := slices.Contains(s.Devices, addr)
			op := "allow"
			if on {
				op = "deny"
			}
			m.command(folders, shortPath(s.Path), "device", op, addr, name, s.Path)
			item := &folders.items[len(folders.items)-1]
			item.key = "share:" + name
			if on {
				item.indicator(true, nil)
				m.exclusionMenu(exclude, name, s, addr)
			}
		}
		addFolder := entry{name: "+", tone: [3]int{40, 200, 70}, run: func() {
			m.chooseFolderFor(func(dir string) { m.execute([]string{"device", "share", addr, suggestedID(dir), dir}) })
		}}
		remove := entry{name: "−", tone: [3]int{230, 40, 40}, confirm: "✓", run: func() { m.execute([]string{"device", "remove", addr}) }}
		m.navigation(folders, false, addFolder)
		card.add("Синхронизировать", folders, nil)
		if len(exclude.items) > 0 {
			m.sub(card, "Исключить", exclude)
		} else {
			card.add("Исключить", nil, func() {
				m.message("Сначала выберите папку в «Синхронизировать»")
			})
		}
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
	add.items = append(add.items, entry{name: "Адрес", field: &raw, run: func() {
		if addr := strings.TrimSpace(raw); addr != "" {
			m.execute([]string{"device", "add", addr})
		}
	}})
	m.navigation(add, false)
	m.navigation(c, false, entry{name: "+", tone: [3]int{40, 200, 70}, child: add})
}
