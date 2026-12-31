package yggsync

import (
	"context"
	"slices"
)

// Inventory is an incremental, display-only view of one connected peer's
// advertised records. It never advances sync cursors or acknowledges history.
// The caller serializes Refresh and Matches.
type Inventory struct {
	session *Session
	name    string
	at      cursor
	matches map[string]uint64
}

// ClearMatches drops provisional badges but keeps the peer cursor so the
// next local edit does not require another full index read.
func (v *Inventory) ClearMatches() { v.matches = nil }

// Refresh reads at most one normal index page per call. Retain only sequence
// numbers of local entries that match the peer's verified version exactly.
func (v *Inventory) Refresh(ctx context.Context, n *Node, name, peer string, pending map[string]bool) bool {
	n.mu.Lock()
	var session *Session
	if n.devices[peer] && n.sharesWith(peer, name) {
		for _, s := range n.of(peer) {
			if s.greeted.Load() && !s.closed.Load() {
				session = s
				break
			}
		}
	}
	n.mu.Unlock()
	if session == nil {
		*v = Inventory{}
		return false
	}
	if session != v.session || name != v.name {
		*v = Inventory{session: session, name: name}
	}
	c := session.collection(name)
	if c == nil || c.away.Load() {
		return false
	}
	var page indexPage
	if err := session.rpc.ask(ctx, "index", indexAsk{name, v.at.Epoch, v.at.After}, &page); err != nil {
		return false
	}
	if page.Epoch == "" || len(page.Epoch) > maxEpoch || session.closed.Load() {
		return false
	}
	if v.at.Epoch != page.Epoch {
		v.ClearMatches()
		v.at = cursor{Epoch: page.Epoch}
	}
	if page.Last < v.at.After || page.More && page.Last == v.at.After {
		return false
	}
	if v.matches == nil {
		v.matches = make(map[string]uint64)
	}
	for key := range v.matches {
		if !pending[key] {
			delete(v.matches, key)
		}
	}
	f := n.filters[name][peer]
	for i := range page.Records {
		r := &page.Records[i]
		delete(v.matches, r.Key)
		if !pending[r.Key] || r.Deleted || f.skips(r.Key) || r.check(n, name) != nil {
			continue
		}
		c.mu.Lock()
		e := c.idx.entries[r.Key]
		if e != nil && !e.Ignored && !e.Deleted && slices.Equal(e.Sig, r.Sig) && c.idx.lacks[r.Key] == "" {
			v.matches[r.Key] = e.Seq
		}
		c.unlock()
	}
	v.at.After = page.Last
	return true
}

// Matches checks the current local version again so a replacement at the
// same path cannot inherit a badge from an earlier scan.
func (v *Inventory) Matches(key string) bool {
	seq, ok := v.matches[key]
	if !ok || v.session.closed.Load() {
		return false
	}
	c := v.session.collection(v.name)
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.unlock()
	e := c.idx.entries[key]
	return e != nil && e.Seq == seq && !e.Deleted && !e.Ignored && c.idx.lacks[key] == ""
}
