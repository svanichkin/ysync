package yggsync

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	protocol  = 3
	pageSize  = 512 << 10 // of an index, about
	pieceSize = 256 << 10 // of an item, asked for at once

	// Of one device's sessions at once: past it the oldest makes room (with a
	// connection cut the device may be back before it is known here), and while
	// twice as many are ending still, new ones are closed. Two devices have two
	// at the most, each having dialed the other.
	maxSessions = 8

	lookAgain  = 10 * time.Minute // with no news, in case one was missed
	retryAfter = 30 * time.Second // what could not be taken
)

type helloMsg struct {
	Metadata    []byte   `json:"metadata,omitempty"`
	Name        string   `json:"name,omitempty"`
	Proto       int      `json:"proto"`
	Collections []string `json:"collections"`
	Key         []byte   `json:"key"` // it signs with
}

type indexAsk struct {
	Collection string `json:"collection"`
	Epoch      string `json:"epoch"` // whose After it is: of another one, all is sent
	After      uint64 `json:"after"`
}

type indexPage struct {
	Epoch   string       `json:"epoch"`
	Last    uint64       `json:"last"`
	More    bool         `json:"more,omitempty"`
	Records list[Record] `json:"records"`
	Seen    list[Seen]   `json:"seen,omitempty"` // with the last page
	Keys    keys         `json:"keys,omitempty"` // of those who signed all this
}

type seenMsg struct {
	Collection string     `json:"collection"`
	Seen       list[Seen] `json:"seen"`
	Keys       keys       `json:"keys,omitempty"`
}

// keys are what devices sign with, by address.
type keys = map[string][][]byte

func signers(rs []Record, ss []Seen) map[string]bool {
	out := map[string]bool{}
	for i := range rs {
		out[rs[i].By] = true
	}
	for i := range ss {
		out[ss[i].Device] = true
	}
	return out
}

type getAsk struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	ID         string `json:"id"` // the content's, Record.id
	From       int64  `json:"from"`
	Size       int64  `json:"size"`
}

type changedMsg struct {
	Collection string `json:"collection"`
}

// Session is a connection with another of the devices. Each side
// answers the other's questions and pulls what it lacks.
type Session struct {
	node *Node
	peer string
	rpc  *rpc
	done chan struct{}

	nth     uint64      // of the node's
	closed  atomic.Bool // by us: it is ending
	greeted atomic.Bool // accepted the peer’s hello

	news    chan struct{} // the peer has changed something
	toTell  chan struct{} // so have we
	mu      sync.Mutex
	pending map[string]bool // the collections to tell of
	pulling chan struct{}   // holds one while a Pull is at it: they take turns
	key     []byte          // the peer's, as it said first
}

// OnlineDevices returns paired devices with at least one open session
// that has completed a valid hello. It does not imply all data is synced.
func (n *Node) OnlineDevices() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var online []string
	for s := range n.sessions {
		if n.devices[s.peer] && s.greeted.Load() && !s.closed.Load() {
			online = append(online, s.peer)
		}
	}
	slices.Sort(online)
	return slices.Compact(online)
}

// Connect begins a session over conn with the device at the address peer, for
// an app with connections of its own: it has made sure that it is that
// device. One that is not ours (Add) is closed at once, as any is after Close. It answers the peer
// from now on; Run, or Pull, takes what the peer has. Of more than eight with
// one device the oldest is closed.
func (n *Node) Connect(ctx context.Context, conn net.Conn, peer string) *Session {
	s := &Session{
		node: n, peer: peer, rpc: newRPC(conn), done: make(chan struct{}),
		news: make(chan struct{}, 1), toTell: make(chan struct{}, 1), pending: map[string]bool{},
		pulling: make(chan struct{}, 1),
	}
	s.rpc.handle = s.answer
	n.mu.Lock()
	n.admitLocked(s)
	n.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	go func() {
		defer close(s.done)
		_ = s.rpc.run(ctx)
		stop()
		n.mu.Lock()
		delete(n.sessions, s)
		if n.of(peer) == nil {
			delete(n.budgets, peer)
		}
		n.mu.Unlock()
	}()
	go s.telling()
	return s
}

// of is the sessions with that device, the oldest first. n.mu is held.
func (n *Node) of(peer string) (out []*Session) {
	for s := range n.sessions {
		if s.peer == peer {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b *Session) int { return cmp.Compare(a.nth, b.nth) })
	return out
}

func (n *Node) admitLocked(s *Session) {
	all := n.of(s.peer)
	n.nth++
	s.nth = n.nth
	n.sessions[s] = true
	b := n.budgets[s.peer]
	if b == nil {
		b = &budget{}
		n.budgets[s.peer] = b
	}
	s.rpc.budget = b
	if n.closed || !n.devices[s.peer] || len(all) >= 2*maxSessions {
		s.Close()
		return
	}
	open := slices.DeleteFunc(all, func(o *Session) bool { return o.closed.Load() })
	for len(open) >= maxSessions {
		open[0].Close()
		open = open[1:]
	}
}

// Close ends the session.
func (s *Session) Close() {
	s.closed.Store(true)
	s.rpc.conn.Close()
}

// Run pulls at once and at every change the peer tells of, until the
// session ends.
func (s *Session) Run(ctx context.Context) error {
	for {
		wait := lookAgain
		if err := s.Pull(ctx); err != nil {
			if e, ok := errors.AsType[*rpcError](err); ok && e.Code == codeProto {
				s.Close()
				return err
			}
			wait = retryAfter
		}
		t := time.NewTimer(wait)
		select {
		case <-s.news:
		case <-t.C:
		case <-s.done:
			t.Stop()
			return s.rpc.err
		case <-ctx.Done():
			t.Stop()
			s.Close()
			return ctx.Err()
		}
		t.Stop()
	}
}

func (n *Node) sharesWith(peer, name string) bool {
	return n.cfg.Shared == nil || slices.Contains(n.cfg.Shared[name], peer)
}
func (s *Session) collection(name string) *collection {
	if !s.node.sharesWith(s.peer, name) {
		return nil
	}
	return s.node.collection(name)
}

// NotifyMetadata asks the paired peer to retrieve a new hello.
func (n *Node) NotifyMetadata(peer string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for s := range n.sessions {
		if s.peer == peer && s.greeted.Load() {
			s.queueChange("")
		}
	}
}

func (s *Session) queueChange(name string) {
	s.mu.Lock()
	s.pending[name] = true
	s.mu.Unlock()
	select {
	case s.toTell <- struct{}{}:
	default:
	}
}

// tell notifies only the sessions sharing this collection.
func (n *Node) tell(c *collection) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for s := range n.sessions {
		if !n.sharesWith(s.peer, c.name) {
			continue
		}
		s.queueChange(c.name)
	}
}

func (s *Session) telling() {
	for {
		select {
		case <-s.done:
			return
		case <-s.toTell:
		}
		s.mu.Lock()
		names := s.pending
		s.pending = map[string]bool{}
		s.mu.Unlock()
		for name := range names {
			_ = s.rpc.notify("changed", changedMsg{name}) // lost with the connection alone
		}
	}
}

func (s *Session) hello() helloMsg {
	// One whose source is away is not to be asked for now.
	names := slices.DeleteFunc(s.node.names(), func(name string) bool { return !s.node.sharesWith(s.peer, name) || s.node.Waiting(name) })
	return helloMsg{Proto: protocol, Collections: names, Key: s.node.public()}
}

// pullSoon has Run look at the peer's again.
func (s *Session) pullSoon() {
	select {
	case s.news <- struct{}{}:
	default:
	}
}

// met learns the key the peer says it signs with: one in a session.
func (s *Session) met(key []byte) error {
	s.mu.Lock()
	first := s.key == nil
	if first {
		s.key = append([]byte{}, key...)
	}
	same := bytes.Equal(s.key, key)
	s.mu.Unlock()
	if !same {
		return errors.New("yggsync: the peer has said another key before")
	}
	if err := s.node.learn(s.peer, key); err != nil {
		return err
	}
	s.greeted.Store(true)
	return nil
}

func (s *Session) answer(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "ping":
		return true, nil
	case "hello":
		var h helloMsg
		if err := json.Unmarshal(params, &h); err != nil {
			return nil, err
		}
		if h.Proto != protocol {
			return nil, &rpcError{codeProto, fmt.Sprintf("speaks protocol %d alone", protocol)}
		}
		if err := s.met(h.Key); err != nil {
			return nil, err
		}
		reply := s.hello()
		if name := s.node.cfg.DeviceName; name != nil {
			reply.Name = name()
		}
		if metadata := s.node.cfg.Metadata; metadata != nil {
			if data := metadata(s.peer); len(data) <= 256<<10 {
				reply.Metadata = data
			}
		}
		return reply, nil
	case "changed":
		s.pullSoon()
		return nil, nil
	case "index":
		var a indexAsk
		if err := json.Unmarshal(params, &a); err != nil {
			return nil, err
		}
		c := s.collection(a.Collection)
		if c == nil {
			return nil, &rpcError{codeFailed, "no such collection"}
		}
		return s.node.filteredPage(c, a, s.node.filters[c.name][s.peer])
	case "pull": // answered when all we have not got yet is here
		if err := s.Pull(ctx); err != nil {
			return nil, &rpcError{codeFailed, "could not take all"}
		}
		return true, nil
	case "seen":
		var m seenMsg
		if err := json.Unmarshal(params, &m); err != nil {
			return nil, err
		}
		c := s.collection(m.Collection)
		if c == nil {
			return nil, nil
		}
		if err := s.node.learnAll(s.peer, m.Keys, c.name, nil, m.Seen); err != nil {
			return nil, err
		}
		c.mu.Lock()
		defer c.unlock()
		if c.closed {
			return nil, nil
		}
		s.node.hearLocked(c, m.Seen)
		return nil, c.idx.flush()
	case "get":
		var a getAsk
		if err := json.Unmarshal(params, &a); err != nil {
			return nil, err
		}
		c := s.collection(a.Collection)
		if c == nil {
			return nil, &rpcError{codeFailed, "no such collection"}
		}
		if s.node.filters[c.name][s.peer].skips(a.Key) {
			return nil, errGone
		}
		return c.piece(a)
	}
	return nil, &rpcError{-32601, "no such method"}
}

func (n *Node) page(c *collection, a indexAsk) (*indexPage, error) {
	return n.filteredPage(c, a, peerFilter{})
}
func (n *Node) filteredPage(c *collection, a indexAsk, f peerFilter) (*indexPage, error) {
	// Filter changes invalidate just this peer’s position in the index.

	c.mu.Lock()
	defer c.unlock()
	if c.closed || c.away.Load() {
		return nil, errGone
	}
	epoch := c.idx.epoch + f.tag
	if a.Epoch == epoch && a.After > c.idx.seq {
		if c.idx.begun { // in this opening: nobody can have more of it
			return nil, errGone
		}
		n.restoredLocked(c)
	}
	epoch = c.idx.epoch + f.tag
	if a.Epoch != epoch {
		a.After = 0
	}
	p := &indexPage{Epoch: epoch}
	p.Records, p.Last, p.More = c.idx.since(a.After, pageSize)
	p.Records = f.keep(p.Records)
	if !p.More && f.tag == "" {
		p.Seen = c.seenLocked()
	}
	p.Keys = n.keysOf(signers(p.Records, p.Seen))
	return p, errors.Join(n.journal.flush(), c.idx.show(p.Last))
}

var errGone = &rpcError{codeGone, "gone"}

func (c *collection) piece(a getAsk) ([]byte, error) {
	c.mu.Lock()
	e := c.idx.entries[a.Key]
	damaged := c.idx.lacks[a.Key] == lackDamaged
	c.unlock()
	if e == nil || e.Deleted || e.id() != a.ID || damaged {
		return nil, errGone
	}
	if a.Size <= 0 || a.Size > pieceSize || a.From < 0 || a.From > e.Size-a.Size {
		return nil, &rpcError{codeFailed, "out of the item"}
	}
	_, done, err := c.uses.enter(context.Background())
	if err != nil {
		return nil, errGone
	}
	defer done()
	it, err := c.src.Stat(a.Key)
	var f Content
	if err == nil {
		if it.Stamp != e.Stamp {
			return nil, errGone
		}
		f, err = c.src.Open(a.Key)
	}
	if errors.Is(err, ErrAway) {
		c.away.Store(true)
		return nil, errGone // and the next hello does not name it
	}
	if plainlyMissing(err) || errors.Is(err, ErrIgnored) {
		return nil, errGone
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, a.Size)
	if n, err := f.ReadAt(b, a.From); n < len(b) {
		return nil, errors.Join(err, errGone)
	}
	return b, nil // the peer checks it: it may have changed since
}

// Sync has each side take what it lacks from the other, and ends when both
// have it: this one takes, the peer does, and this one once more, what came of
// the conflicts the peer settled. What could not be taken the first time may
// have waited for just that.
func (s *Session) Sync(ctx context.Context) error {
	_ = s.Pull(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.rpc.callFor(ctx, 0, "pull", struct{}{})
	if ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	}
	return errors.Join(err, s.Pull(ctx))
}

// Pull takes all the peer has that is news here. What could not be taken is
// in the error, and is asked for again the next time. A collection whose
// source is away (Node.Waiting) is passed over. Of two devices the one of the
// lower address settles a conflict, as it pulls: see Sync.
func (s *Session) Pull(ctx context.Context) error {
	select {
	case s.pulling <- struct{}{}:
		defer func() { <-s.pulling }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil { // select may take the turn even so
		return err
	}
	var h helloMsg
	if err := s.rpc.ask(ctx, "hello", s.hello(), &h); err != nil {
		return err
	}
	if h.Proto != protocol {
		return &rpcError{codeProto, fmt.Sprintf("speaks protocol %d", h.Proto)}
	}
	if err := s.met(h.Key); err != nil {
		return err
	}
	if receive := s.node.cfg.OnMetadata; receive != nil && len(h.Metadata) > 0 && len(h.Metadata) <= 256<<10 {
		receive(s.peer, h.Metadata)
	}
	if receive := s.node.cfg.OnDeviceName; receive != nil && h.Name != "" && len(h.Name) <= 256 {
		receive(s.peer, h.Name)
	}
	var errs []error
	for _, name := range s.node.names() {
		if c := s.collection(name); c != nil && !c.away.Load() && slices.Contains(h.Collections, name) {
			var err error
			started := time.Now()
			var complete bool
			wait := 5 * time.Millisecond
			for try := range 5 { // what changed there as we read is read again
				if try > 0 { // but not at once: the peer may be writing it still
					select {
					case <-time.After(wait):
						wait *= 2
					case <-ctx.Done():
						return errors.Join(append(errs, ctx.Err())...)
					}
				}
				if complete, err = s.pull(ctx, c); !errors.Is(err, errAgain) {
					break
				}
			}
			if err == nil {
				err = s.mend(ctx, c)
			}
			if complete && err == nil && ctx.Err() == nil && !c.away.Load() {
				s.finishDownloads(ctx, c, started)
			}
			if c.away.Load() || errors.Is(err, errClosed) || errors.Is(err, ErrAway) {
				continue // it waits, or is shared no more: nothing is wrong
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
			}
		}
	}
	return errors.Join(errs...)
}

// Ping measures an RPC round trip over an existing paired session.
// It never dials a device or changes its online status.
func (n *Node) Ping(ctx context.Context, peer string) (time.Duration, error) {
	n.mu.Lock()
	var link *Session
	if n.devices[peer] {
		for _, s := range n.of(peer) {
			if s.greeted.Load() && !s.closed.Load() {
				link = s
				break
			}
		}
	}
	n.mu.Unlock()
	if link == nil {
		return 0, net.ErrClosed
	}
	start := time.Now()
	var pong bool
	err := link.rpc.ask(ctx, "ping", struct{}{}, &pong)
	elapsed := time.Since(start)
	// Older peers return a correlated method-not-found response, which
	// measures the same round trip without requesting sync metadata.
	if err != nil {
		if e, ok := errors.AsType[*rpcError](err); !ok || e.Code != -32601 {
			return 0, err
		}
	} else if !pong {
		return 0, errors.New("ysync: missing ping response")
	}
	return elapsed, nil
}

// Only a completed index and repair pass can retire abandoned downloads.
// An unavailable source can return no error while leaving the index incomplete.
func (s *Session) finishDownloads(ctx context.Context, c *collection, started time.Time) {
	src, ok := c.src.(interface {
		DownloadsComplete(string, time.Time, []string)
	})
	if !ok {
		return
	}
	ctx, done, err := c.uses.enter(ctx)
	if err != nil {
		return
	}
	defer done()
	c.mu.Lock()
	ready := !c.closed && len(c.idx.lacks) == 0
	c.unlock()
	if !ready || ctx.Err() != nil {
		return
	}
	peers := slices.DeleteFunc(s.node.Devices(), func(peer string) bool { return !s.node.sharesWith(peer, c.name) })
	if slices.Contains(peers, s.peer) {
		src.DownloadsComplete(s.peer, started, peers)
	}
}
