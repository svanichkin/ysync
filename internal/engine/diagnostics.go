package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func ActivePeers(peers []core.PeerInfo) int {
	count := 0
	for _, p := range peers {
		if p.Up && len(p.Key) > 0 {
			count++
		}
	}
	return count
}

const PeerInterval = 500 * time.Millisecond

type Diagnostics struct {
	Peers        int
	Online       []string
	DeniedFolder string `json:"DeniedFolder,omitempty"`
}

// Publish only changes, and stop polling before the network closes.
func ReportPeers(home string, count func() int, online func() []string) func() {
	return reportPeers(home, count, online, func() *string { return nil })
}
func reportPeers(home string, count func() int, online func() []string, denied func() *string) func() {
	path := filepath.Join(home, "daemon.peers")
	last := Diagnostics{Peers: -1}
	update := func() {
		next := Diagnostics{Peers: count(), Online: online()}
		if path := denied(); path != nil {
			next.DeniedFolder = *path
		}
		if next.DeniedFolder == last.DeniedFolder && next.Peers == last.Peers && slices.Equal(next.Online, last.Online) {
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
		tick := time.NewTicker(PeerInterval)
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
