package engine

import (
	"context"
	"crypto/ed25519"
	"path/filepath"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/ysync/internal/profile"
)

type ChangeKind uint8

const (
	Changed ChangeKind = iota
	Deleted
	Settled
	Added
	Received
)

type Change struct {
	Seq                uint64
	At                 time.Time
	Path, Author, Peer string
	Kind               ChangeKind
}

// WalkChanges streams one folder's changes and returns the last journal sequence.
// Pass the first page's sequence as through to keep subsequent pages consistent.
func WalkChanges(ctx context.Context, home, id string, through *uint64, visit func(Change)) (uint64, error) {
	key, err := profile.ReadKey(home)
	if err != nil {
		return 0, err
	}
	var last uint64
	if through != nil {
		last = *through
	}
	// First sighting is evidence of an addition only with an untrimmed journal.
	seen := make(map[string]bool)
	first := true
	var complete bool
	for e, err := range y.ReadHistory(filepath.Join(home, "state"), key.Public().(ed25519.PublicKey)) {
		if err != nil {
			return 0, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if first {
			complete = e.N == 1
			first = false
		}
		if through != nil && e.N > last {
			break
		}
		if through == nil {
			last = e.N
		}
		if e.Change.Collection != id {
			continue
		}
		present, known := seen[e.Change.Key]
		seen[e.Change.Key] = !e.Change.Deleted
		kind := Changed
		switch {
		case e.Change.Deleted:
			kind = Deleted
		case e.What == y.EventSettled:
			kind = Settled
		case !present && (known || complete):
			kind = Added
		case e.What == y.EventTaken:
			kind = Received
		}
		visit(Change{Seq: e.N, At: time.UnixMilli(e.At), Path: e.Change.Key, Author: e.Change.By, Peer: e.Peer, Kind: kind})
	}
	return last, nil
}
