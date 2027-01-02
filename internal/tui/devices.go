package tui

import (
	"strings"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func (m *classic) selfCard(addr, stored string) *column {
	card := &column{apart: 1}
	fallback := profile.DefaultDeviceName()
	display := func() string {
		if stored != "" {
			return stored
		}
		return fallback
	}
	value := display()

	card.items = append(card.items, entry{name: tr("Name"), field: &value, leave: func() {
		if value == display() {
			return
		}
		next := strings.TrimSpace(value)
		if err := profile.SaveName(m.home, addr, stored, next); err != nil {
			m.recordError(err)
		} else {
			stored = next
		}
		value = display()
	}})
	m.copyRow(card, addr, addr)
	return card
}

func (m *classic) devicesMenu(c *column, cfg profile.Config, snapshot *engine.Diagnostics) {
	peers, err := profile.SavedDevices(m.home)
	if err != nil {
		c.add(tr("DeviceError"), nil, func() { m.message(err.Error()) })
	}
	if len(peers) > 0 {
		c.apart = 1
	}
	for _, addr := range peers {
		card, details := new(column), new(column)
		m.copyRow(details, addr, addr)
		m.sub(card, tr("Address"), details)
		card.items = append(card.items, entry{name: tr("Synchronization"), key: "sync", child: m.syncMenu(cfg, addr)})
		remove := deleteItem(func() { m.execute([]string{"device", "remove", addr}) })
		label := cfg.Names[addr]
		if label == "" {
			label = addr
		}
		m.navigation(card, false, remove)
		c.add(profile.Clean(label), card, nil)
		item := &c.items[len(c.items)-1]
		item.key = "peer:" + addr
		item.showConnection(snapshot)
	}
	add := new(column)
	var raw string
	add.items = append(add.items, entry{name: tr("Address"), field: &raw, valid: required, run: func() {
		if m.checkFields(add) {
			m.execute([]string{"device", "add", strings.TrimSpace(raw)})
		}
	}})
	m.navigation(add, false)
	m.navigation(c, false, entry{name: "+", tone: [3]int{40, 200, 70}, child: add})
}
