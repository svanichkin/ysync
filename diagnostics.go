package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func activePeers(peers []core.PeerInfo) int {
	count := 0
	for _, p := range peers {
		if p.Up && len(p.Key) > 0 {
			count++
		}
	}
	return count
}

const peerInterval = 500 * time.Millisecond

type diagnostics struct {
	Peers  int
	Online []string
}

// Publish only changes, and stop polling before the network closes.
func reportPeers(home string, count func() int, online func() []string) func() {
	path := filepath.Join(home, "daemon.peers")
	last := diagnostics{Peers: -1}
	update := func() {
		next := diagnostics{count(), online()}
		if next.Peers == last.Peers && slices.Equal(next.Online, last.Online) {
			return
		}
		tmp, err := os.CreateTemp(home, ".peers-*")
		if err != nil {
			return
		}
		defer os.Remove(tmp.Name())
		err = json.NewEncoder(tmp).Encode(next)
		if closeErr := tmp.Close(); err == nil && closeErr == nil && os.Rename(tmp.Name(), path) == nil {
			last = next
		}
	}
	update()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(peerInterval)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				update()
			}
		}
	}()
	return func() { close(stop); <-done; os.Remove(path) }
}

func readDiagnostics(home string, on bool) *diagnostics {
	if !on {
		return nil
	}
	if waitingForSetup(home) {
		return &diagnostics{}
	}
	b, err := os.ReadFile(filepath.Join(home, "daemon.peers"))
	var d diagnostics
	if err != nil || json.Unmarshal(b, &d) != nil || d.Peers < 0 {
		return nil
	}
	return &d
}

func (e *entry) showConnection(d *diagnostics) {
	e.mark = "●"
	e.tone = [3]int{128, 128, 128}
	if e.key == "peers" {
		e.name = tr("UnknownPeers")
	}
	if d == nil {
		return
	}
	var on bool
	if e.key == "peers" {
		e.name = fmt.Sprintf(tr("Peers"), d.Peers)
		on = d.Peers > 0
	} else {
		_, on = slices.BinarySearch(d.Online, strings.TrimPrefix(e.key, "peer:"))
	}
	e.tone = [3]int{230, 40, 40}
	if on {
		e.tone = [3]int{40, 200, 70}
	}
}
