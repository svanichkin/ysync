package engine

import (
	"context"

	"github.com/svanichkin/ysync/internal/profile"

	"net"
	"path/filepath"
	"testing"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func TestMonitorSeen(t *testing.T) {
	d := deviceStatus(100, map[string]string{"a": "Laptop"}, []string{"a", "b"}, []string{"a"}, nil)
	if len(d) != 2 || !d[0].Online || d[0].Name != "Laptop" || d[1].Seen != 0 || d[1].Online {
		t.Fatal(d)
	}
	d = deviceStatus(200, nil, []string{"a"}, nil, d)
	if len(d) != 1 || d[0].Online || d[0].Seen != 100 || d[0].Name != "a" {
		t.Fatal(d)
	}
}

func TestMonitorLinks(t *testing.T) {
	key := make([]byte, 32)
	key[0] = 255
	devices := []monitorDevice{{Address: y.AddressOf(key), Online: true}, {Address: "other", Online: true}, {Address: y.AddressOf(key), Link: "LAN"}}
	for _, tc := range []struct {
		uri, want string
		up        bool
	}{
		{"tcp://127.0.0.1:3030", "P2P", true},
		{"tls://127.0.0.1:3030", "P2P", true},
		{"sockstls://127.0.0.1:1234/[fe80::1]:9999", "P2P", true},
		{"tcp://127.0.0.1:3030", "P2P", true},
		{"tls://192.168.1.2:234", "P2P", true},
		{"tls://[fe80::3%25en0]:234", "P2P", true},
		{"tls://203.0.113.3:234", "P2P", true},
		{"tcp://127.0.0.1:3030", "YGG", false},
	} {
		setDeviceLinks(devices, []core.PeerInfo{{Key: key, URI: tc.uri, Up: tc.up}})
		if devices[0].Link != tc.want || devices[1].Link != "YGG" || devices[2].Link != "" {
			t.Fatalf("%+v: %+v", tc, devices)
		}
	}
}

func TestSessionLatency(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	open := func() *y.Node {
		h := t.TempDir()
		if err := profile.InitHome(h); err != nil {
			t.Fatal(err)
		}
		k, err := profile.ReadKey(h)
		if err != nil {
			t.Fatal(err)
		}
		n, err := y.Open(y.Config{Dir: filepath.Join(h, "state"), Address: profile.Address(k), Key: k})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { n.Close() })
		return n
	}
	a, b := open(), open()
	if err := a.Add(b.Address()); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(a.Address()); err != nil {
		t.Fatal(err)
	}
	l, r := net.Pipe()
	left := a.Connect(ctx, l, b.Address())
	defer left.Close()
	right := b.Connect(ctx, r, a.Address())
	defer right.Close()
	if _, err := a.Ping(ctx, b.Address()); err == nil {
		t.Fatal("probe before hello")
	}
	if err := left.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	devices := []monitorDevice{{Address: b.Address(), Online: true}, {Address: "absent", Online: true, RTTUs: 100}, {Address: b.Address(), RTTUs: 100}}
	measureLatency(ctx, devices, a.Ping)
	if devices[0].RTTUs <= 0 || devices[1].RTTUs != 0 || devices[2].RTTUs != 0 || !devices[1].Online {
		t.Fatal(devices)
	}
	cancel()
	measureLatency(ctx, devices, a.Ping)
	if devices[0].RTTUs != 0 {
		t.Fatal("stale latency")
	}
}
