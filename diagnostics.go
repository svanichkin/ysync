package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

// Publish only changes, and stop polling before the network closes.
func reportPeers(home string, peers func() []core.PeerInfo) func() {
	path := filepath.Join(home, "daemon.peers")
	last := -1
	update := func() {
		n := activePeers(peers())
		if n == last {
			return
		}
		tmp, err := os.CreateTemp(home, ".peers-*")
		if err != nil {
			return
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(strconv.Itoa(n))
		if closeErr := tmp.Close(); err == nil && closeErr == nil && os.Rename(tmp.Name(), path) == nil {
			last = n
		}
	}
	update()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(2 * time.Second)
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

func (e *entry) refreshPeers(home string, on bool) {
	e.mark = "●"
	e.name = "Пиры: —"
	e.tone = [3]int{128, 128, 128}
	if !on {
		return
	}
	count := 0
	if !waitingForSetup(home) {
		b, err := os.ReadFile(filepath.Join(home, "daemon.peers"))
		if err != nil {
			return
		}
		count, err = strconv.Atoi(string(b))
		if err != nil || count < 0 {
			return
		}
	}
	e.name = fmt.Sprintf("Пиры: %d", count)
	e.tone = [3]int{230, 40, 40}
	if count > 0 {
		e.tone = [3]int{40, 200, 70}
	}
}
