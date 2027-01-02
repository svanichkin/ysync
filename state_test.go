package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDaemonSnapshotIgnoresStalePeers(t *testing.T) {
	home := t.TempDir()
	if err := initHome(home); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	for name, val := range map[string]string{"daemon.ready": "stale", "daemon.peers": `{"Peers":3,"Online":["old"]}`} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(val), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if state, e := control(home, "status"); e != nil || state != "stopped" {
		t.Fatal(state, e)
	}
	if on, d, e := daemonSnapshot(home); e != nil || on || d != nil {
		t.Fatal(on, d, e)
	}
	lock, e := daemonLock(home)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if e = os.Remove(filepath.Join(home, "daemon.ready")); e != nil {
		t.Fatal(e)
	}
	if state, e := control(home, "status"); e != nil || state != "waiting" {
		t.Fatal(state, e)
	}
	if on, d, e := daemonSnapshot(home); e != nil || !on || d == nil || d.Peers != 0 || len(d.Online) != 0 {
		t.Fatal(on, d, e)
	}
}
