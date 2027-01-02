package daemon

import (
	"errors"
	"github.com/svanichkin/ysync/internal/profile"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestStartupRequiresLiveGeneration(t *testing.T) {
	h := t.TempDir()
	if err := profile.InitHome(h); err != nil {
		t.Fatal(err)
	}
	lock, err := Lock(h)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	put := func(name, value string) {
		if err := os.WriteFile(filepath.Join(h, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("daemon.ready", "old")
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if _, e := awaitDaemon(h, []byte("old"), nil); e == nil || time.Since(start) != 30*time.Second {
			t.Fatal(e)
		}
		exit := make(chan error, 1)
		exit <- errors.New("early failure")
		if _, e := awaitDaemon(h, nil, exit); e == nil {
			t.Fatal("ignored child failure")
		}
		for _, tc := range []struct{ marker, state string }{{"waiting:fresh", "waiting"}, {"fresh", "running"}} {
			put("daemon.ready", tc.marker)
			if s, e := awaitDaemon(h, []byte("old"), nil); s != tc.state || e != nil {
				t.Fatal(s, e)
			}
			for _, invalid := range []string{"{", `{"Peers":-1}`} {
				put("daemon.peers", invalid)
				if ReadDiagnostics(h, true) != nil {
					t.Fatal(invalid)
				}
			}
			put("daemon.peers", `{"Peers":2,"Online":["phone"]}`)
			s, d, e := Snapshot(h)
			if e != nil || s != tc.state || d == nil || d.Peers != 2 || len(d.Online) != 1 || d.Online[0] != "phone" {
				t.Fatal(s, d, e)
			}
		}
	})
}
func TestInvalidSupervisorProfile(t *testing.T) {
	h := t.TempDir()
	if Watch(t.Context(), h) == nil {
		t.Fatal("watch without identity")
	}
	if on, e := watching(h); on || e != nil {
		t.Fatal(on, e)
	}
	if _, e := Autostart("", "enable"); e == nil {
		t.Fatal("empty home")
	}
	if _, e := Autostart(h+"\n", "status"); e == nil {
		t.Fatal("control character")
	}
}
