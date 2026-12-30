package main

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"

	y "github.com/svanichkin/yggsync"
)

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
	if err != nil {
		return errors.New("Некорректный адрес")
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
		for name, s := range c.Shares {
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

func (m *classic) devicesMenu(c *column, cfg config) {
	peers, err := y.SavedDevices(filepath.Join(m.home, "state"))
	if err != nil {
		c.add("Ошибка списка устройств", nil, func() { m.message(err.Error()) })
	}
	if len(peers) > 0 {
		c.apart = 1
	}
	for _, addr := range peers {
		card := new(column)
		for _, name := range slices.Sorted(maps.Keys(cfg.Shares)) {
			s := cfg.Shares[name]
			on := slices.Contains(s.Devices, addr)
			op := "allow"
			if on {
				op = "deny"
			}
			m.command(card, shortPath(s.Path), "device", op, addr, name, s.Path)
			item := &card.items[len(card.items)-1]
			item.key = "share:" + name
			if on {
				item.indicator(true, nil)
			}
		}
		addFolder := entry{name: "+", tone: [3]int{40, 200, 70}, run: func() {
			m.chooseFolderFor(func(dir string) { m.execute([]string{"device", "share", addr, suggestedID(dir), dir}) })
		}}
		remove := entry{name: "−", tone: [3]int{230, 40, 40}, confirm: "✓", run: func() { m.execute([]string{"device", "remove", addr}) }}
		m.navigation(card, false, addFolder, remove)
		c.add(addr, card, nil)
	}
	add := new(column)
	var value string
	add.items = append(add.items, entry{name: "Адрес", field: &value, run: func() {
		raw := strings.TrimSpace(value)
		if raw != "" {
			m.execute([]string{"device", "add", raw})
		}
	}})
	m.navigation(add, false)
	m.navigation(c, false, entry{name: "+", tone: [3]int{40, 200, 70}, child: add})
}
