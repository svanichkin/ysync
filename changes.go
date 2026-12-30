package main

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"path/filepath"
	"slices"
	"strings"
	"time"

	y "github.com/svanichkin/yggsync"
)

const changePageSize = 100

type fileChange struct {
	seq                uint64
	logRank            int
	at                 time.Time
	path, author, peer string
	style              activityStyle
}
type changePage struct {
	id      string
	rows    []fileChange
	names   map[string]string
	older   bool
	logs    []logLine
	lastSeq uint64
}

// Break timestamp ties by file sequence or position in the log snapshot.
func newestFirst(a, b fileChange) int {
	if d := b.at.Compare(a.at); d != 0 {
		return d
	}
	if d := cmp.Compare(b.seq, a.seq); d != 0 {
		return d
	}
	return cmp.Compare(b.logRank, a.logRank)
}

// Bound memory even when the clock moved backwards during sync.
func (p *changePage) trim() {
	slices.SortFunc(p.rows, newestFirst)
	if len(p.rows) > changePageSize {
		p.older = true
		clear(p.rows[changePageSize:])
		p.rows = p.rows[:changePageSize]
	}
}

func readChanges(ctx context.Context, home, id string, previous *changePage) (*changePage, error) {
	key, err := readKey(home)
	if err != nil {
		return nil, err
	}
	cfg, err := load(home)
	if err != nil {
		return nil, err
	}
	p := &changePage{id: id, names: cfg.Names}
	if previous == nil {
		p.logs = readLogs(home, id)
	} else {
		p.logs, p.lastSeq = previous.logs, previous.lastSeq
	}
	add := func(row fileChange) {
		if previous != nil && newestFirst(row, previous.rows[len(previous.rows)-1]) <= 0 {
			return
		}
		p.rows = append(p.rows, row)
		if len(p.rows) == 2*changePageSize {
			p.trim()
		}
	}
	for i, l := range p.logs {
		add(fileChange{logRank: len(p.logs) - i, at: l.at, path: l.text, style: l.style})
	}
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
		if previous != nil && e.N > p.lastSeq {
			break
		}
		if previous == nil {
			p.lastSeq = e.N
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
		add(fileChange{seq: e.N, at: time.UnixMilli(e.At), path: e.Change.Key, author: e.Change.By, peer: e.Peer, style: style})
	}
	p.trim()
	return p, nil
}
func (m *classic) requestChanges(id string, previous *changePage) {
	m.busy = true
	done := m.done
	go func() {
		p, err := readChanges(m.ctx, m.home, id, previous)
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
		if v.logRank > 0 {
			c.items = append(c.items, m.logEntry(logLine{at: v.at, text: v.path, style: v.style}))
			continue
		}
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
		c.items = append(c.items, entry{name: tr("Older"), icon: ">", run: func() { m.requestChanges(p.id, p) }})
	}
	m.navigation(c, false)
	m.push(c)
}
