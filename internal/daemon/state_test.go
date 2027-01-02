package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/svanichkin/ysync/internal/profile"
)

func TestDaemonSnapshotIgnoresStalePeers(t *testing.T) {
	home := t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	for name, val := range map[string]string{"daemon.ready": "stale", "daemon.peers": `{"Peers":3,"Online":["old"]}`} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(val), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if state, e := Control(home, "status"); e != nil || state != "stopped" {
		t.Fatal(state, e)
	}
	if state, d, e := Snapshot(home); e != nil || state != "stopped" || d != nil {
		t.Fatal(state, d, e)
	}
	lock, e := Lock(home)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if e = os.Remove(filepath.Join(home, "daemon.ready")); e != nil {
		t.Fatal(e)
	}
	if state, e := Control(home, "status"); e != nil || state != "waiting" {
		t.Fatal(state, e)
	}
	if state, d, e := Snapshot(home); e != nil || state != "waiting" || d != nil {
		t.Fatal(state, d, e)
	}
}
