package main

import (
	y "github.com/svanichkin/yggsync"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
	"testing"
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
		up, auto  bool
	}{
		{"tcp://127.0.0.1:3030", "P2P", true, true},
		{"tls://127.0.0.1:3030", "LAN", true, true},
		{"sockstls://127.0.0.1:1234/[fe80::1]:9999", "LAN", true, true},
		{"tcp://127.0.0.1:3030", "LAN", true, false},
		{"tls://192.168.1.2:234", "LAN", true, false},
		{"tls://[fe80::3%25en0]:234", "LAN", true, true},
		{"tls://203.0.113.3:234", "P2P", true, false},
		{"tcp://127.0.0.1:3030", "YGG", false, true},
	} {
		setDeviceLinks(devices, []core.PeerInfo{{Key: key, URI: tc.uri, Up: tc.up}}, tc.auto)
		if devices[0].Link != tc.want || devices[1].Link != "YGG" || devices[2].Link != "" {
			t.Fatalf("%+v: %+v", tc, devices)
		}
	}
}
