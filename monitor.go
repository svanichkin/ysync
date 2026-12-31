package main

import (
	"encoding/json"
	"log"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

type monitorDevice struct {
	Address, Name string
	Online        bool
	Link          string `json:"Link,omitempty"`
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
		name := clean(names[a])
		if name == "" {
			name = a
		}
		rows = append(rows, monitorDevice{Address: a, Name: name, Online: connected, Seen: seen[a]})
	}
	return rows
}

// The app and widget track the standard profile, independently of Finder badges.
func startMonitor(home string, c config, n *y.Node, fs map[string]*folder.Folder, peers func() []core.PeerInfo) func() {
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
	stop, done := make(chan struct{}), make(chan struct{})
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
			state.Peers = activePeers(links)
			// Labels change independently of the running sync configuration.
			if current, err := load(home); err == nil {
				c.Names = current.Names
			}
			state.Devices = deviceStatus(state.Updated, c.Names, n.Devices(), n.OnlineDevices(), state.Devices)
			setDeviceLinks(state.Devices, links, c.automaticNetwork())
			state.Folders = make([]monitorFolder, 0, len(fs))
			for id, f := range fs {
				row := monitorFolder{Name: clean(filepath.Base(c.Shares[id].Path)), Waiting: f.Waiting(), Conflicts: -1}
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
			case <-stop:
				state.Updated = 0
				_ = publishSnapshot(path, state)
				return
			case <-tick.C:
			}
		}
	}()
	return func() { close(stop); <-done }
}

// Only a live one-hop peer matching the device qualifies as a direct link.
// ygg v0.7.3 bridges QUIC through TCP loopback and LAN through TLS
// loopback (incoming) or a local SOCKS TLS proxy (outgoing).
func setDeviceLinks(devices []monitorDevice, peers []core.PeerInfo, automatic bool) {
	links := make(map[string]string)
	for _, p := range peers {
		if !p.Up {
			continue
		}
		addr := y.AddressOf(p.Key)
		if addr == "" || links[addr] == "LAN" {
			continue
		}
		links[addr] = "P2P"
		u, err := url.Parse(p.URI)
		if err != nil {
			continue
		}
		ip, err := netip.ParseAddr(u.Hostname())
		if err != nil {
			continue
		}
		ip = ip.Unmap()
		if ip.IsLinkLocalUnicast() || ip.IsPrivate() || (ip.IsLoopback() && (!automatic || u.Scheme == "tls" || u.Scheme == "sockstls")) {
			links[addr] = "LAN"
		}
	}
	for i := range devices {
		d := &devices[i]
		d.Link = ""
		if d.Online {
			d.Link = links[d.Address]
			if d.Link == "" {
				d.Link = "YGG"
			}
		}
	}
}
