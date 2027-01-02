package engine

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/svanichkin/ysync/internal/profile"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

type monitorDevice struct {
	Address, Name string
	Online        bool
	Link          string `json:"Link,omitempty"`
	RTTUs         int64  `json:"RTTUs,omitempty"`
	Seen          int64
}
type monitorFolder struct {
	Name      string
	Waiting   bool
	Conflicts int
}
type monitorState struct {
	Updated int64
	Peers   int
	Devices []monitorDevice
	Folders []monitorFolder
}

func deviceStatus(now int64, names map[string]string, devices, online []string, prior []monitorDevice) []monitorDevice {
	seen := map[string]int64{}
	for _, d := range prior {
		if d.Seen <= now {
			seen[d.Address] = d.Seen
		}
	}
	rows := make([]monitorDevice, 0, len(devices))
	for _, a := range devices {
		_, connected := slices.BinarySearch(online, a)
		if connected {
			seen[a] = now
		}
		name := profile.Clean(names[a])
		if name == "" {
			name = a
		}
		rows = append(rows, monitorDevice{Address: a, Name: name, Online: connected, Seen: seen[a]})
	}
	return rows
}

// The app and widget track the standard profile, independently of Finder badges.
func startMonitor(home string, c profile.Config, n *y.Node, fs map[string]*folder.Folder, peers func() []core.PeerInfo) func() {
	noop := func() {}
	if runtime.GOOS != "darwin" {
		return noop
	}
	base, err := os.UserConfigDir()
	if err != nil || filepath.Clean(home) != filepath.Join(base, "ysync") {
		return noop
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return noop
	}
	path := filepath.Join(cache, "io.svanichkin.ysync.monitor", "status.json")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		var state monitorState
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &state)
		}
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		failed := false
		for {
			state.Updated = time.Now().Unix()
			links := peers()
			state.Peers = ActivePeers(links)
			// Labels change independently of the running sync configuration.
			if current, err := profile.Load(home); err == nil {
				c.Names = current.Names
			}
			state.Devices = deviceStatus(state.Updated, c.Names, n.Devices(), n.OnlineDevices(), state.Devices)
			setDeviceLinks(state.Devices, links)
			measureLatency(ctx, state.Devices, n.Ping)
			state.Folders = make([]monitorFolder, 0, len(fs))
			for id, f := range fs {
				row := monitorFolder{Name: profile.Clean(filepath.Base(c.Shares[id].Path)), Waiting: f.Waiting(), Conflicts: -1}
				if !row.Waiting {
					if list, e := f.Conflicts(); e == nil {
						row.Conflicts = len(list)
					}
				}
				state.Folders = append(state.Folders, row)
			}
			if err := publishSnapshot(path, state); err != nil {
				if !failed {
					log.Printf("monitor: %v", err)
				}
				failed = true
			} else {
				failed = false
			}
			select {
			case <-ctx.Done():
				state.Updated = 0
				_ = publishSnapshot(path, state)
				return
			case <-tick.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}

// A matching one-hop peer is direct, including LAN discovery.
func setDeviceLinks(devices []monitorDevice, peers []core.PeerInfo) {
	direct := make(map[string]bool)
	for _, p := range peers {
		if addr := y.AddressOf(p.Key); p.Up && addr != "" {
			direct[addr] = true
		}
	}
	for i := range devices {
		d := &devices[i]
		d.Link = ""
		if d.Online {
			d.Link = "YGG"
			if direct[d.Address] {
				d.Link = "P2P"
			}
		}
	}
}

// Bound the entire sample, even if multiple peers are unreachable.
func measureLatency(parent context.Context, devices []monitorDevice, ping func(context.Context, string) (time.Duration, error)) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i := range devices {
		d := &devices[i]
		d.RTTUs = 0
		if d.Online {
			wg.Go(func() {
				if rtt, err := ping(ctx, d.Address); err == nil {
					d.RTTUs = max(1, rtt.Microseconds())
				}
			})
		}
	}
	wg.Wait()
}
