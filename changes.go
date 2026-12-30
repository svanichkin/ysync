package main

import (
	"context"
	"crypto/ed25519"
	"path/filepath"
	"strings"
	"time"

	y "github.com/svanichkin/yggsync"
)

const changePageSize = 100

type fileChange struct {
	seq                uint64
	at                 time.Time
	path, author, peer string
	style              activityStyle
}
type changePage struct {
	id    string
	rows  []fileChange
	names map[string]string
	older bool
}

// Journal sequence numbers remain ordered across clock changes. Keep at
// most one page of matching events, without retaining file metadata.
func readChanges(ctx context.Context, home, id string, before uint64) (*changePage, error) {
	key, err := readKey(home)
	if err != nil {
		return nil, err
	}
	cfg, err := load(home)
	if err != nil {
		return nil, err
	}
	p := &changePage{id: id, names: cfg.Names}
	var ring [changePageSize]fileChange
	count := 0
	// First sighting is evidence of an addition only with an untrimmed journal.
	seen := make(map[string]bool)
	first := true
	var complete bool
	for e, err := range y.ReadHistory(filepath.Join(home, "state"), key.Public().(ed25519.PublicKey)) {
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if first {
			complete = e.N == 1
			first = false
		}
		if before != 0 && e.N >= before {
			break
		}
		if e.Change.Collection != id {
			continue
		}
		present, known := seen[e.Change.Key]
		seen[e.Change.Key] = !e.Change.Deleted
		style := changedStyle
		switch {
		case e.Change.Deleted:
			style = deletedStyle
		case e.What == y.EventSettled:
			style = settledStyle
		case !present && (known || complete):
			style = addedStyle
		case e.What == y.EventTaken:
			style = receivedStyle
		}
		ring[count%len(ring)] = fileChange{seq: e.N, at: time.UnixMilli(e.At), path: e.Change.Key, author: e.Change.By, peer: e.Peer, style: style}
		count++
	}
	p.older = count > len(ring)
	for i := 0; i < min(count, len(ring)); i++ {
		p.rows = append(p.rows, ring[(count-1-i)%len(ring)])
	}
	return p, nil
}
func (m *classic) requestChanges(id string, before uint64) {
	m.busy = true
	done := m.done
	go func() {
		p, err := readChanges(m.ctx, m.home, id, before)
		done <- menuResult{args: []string{"changes"}, changes: p, err: err}
	}()
}
func (p *changePage) device(addr string) string {
	if name := p.names[addr]; name != "" {
		return clean(name) + " · " + clean(addr)
	}
	return clean(addr)
}
func (m *classic) showChanges(p *changePage) {
	if len(p.rows) == 0 {
		m.message(tr("NoEntries"))
		return
	}
	c := new(column)
	for _, v := range p.rows {
		stamp := v.at.Local().Format("02.01.2006 15:04:05")
		path := clean(v.path)
		c.items = append(c.items, v.style.row(v.at, path, func() {
			lines := []string{path, stamp + " · " + tr(v.style.key), tr("Author") + " · " + p.device(v.author)}
			if v.peer != "" {
				lines = append(lines, tr("ReceivedFrom")+" · "+p.device(v.peer))
			}
			m.message(strings.Join(lines, "\n"))
		}))
	}
	if p.older {
		c.apart = len(c.items)
		c.items = append(c.items, entry{name: tr("Older"), icon: ">", run: func() { m.requestChanges(p.id, p.rows[len(p.rows)-1].seq) }})
	}
	m.navigation(c, false)
	m.push(c)
}
