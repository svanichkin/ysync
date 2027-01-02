package engine

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/ysync/internal/profile"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func TestMonitorClearsLiveTimestampOnShutdown(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	h := filepath.Join(base, "ysync")
	if err = profile.InitHome(h); err != nil {
		t.Fatal(err)
	}
	key, err := profile.ReadKey(h)
	if err != nil {
		t.Fatal(err)
	}
	n, err := y.Open(y.Config{Key: key, Address: profile.Address(key), Dir: filepath.Join(h, "state")})
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	if err = n.Add("200::1"); err != nil {
		t.Fatal(err)
	}
	if err = profile.SaveName(h, "200::1", "", "phone"); err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cache, "io.svanichkin.ysync.monitor", "status.json")
	if err = publishSnapshot(path, monitorState{Updated: 1, Devices: []monitorDevice{{Address: "200::1", Seen: 42}}}); err != nil {
		t.Fatal(err)
	}
	stop := startMonitor(h, profile.Config{}, n, nil, func() []core.PeerInfo {
		return []core.PeerInfo{{Up: true, Key: key.Public().(ed25519.PublicKey)}, {Up: false, Key: key.Public().(ed25519.PublicKey)}}
	})
	stop()
	var got monitorState
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Updated != 0 || got.Peers != 1 || len(got.Devices) != 1 || got.Devices[0].Name != "phone" || got.Devices[0].Seen != 42 || got.Devices[0].Online {
		t.Fatalf("%+v", got)
	}
}
