package engine

import (
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/ygg"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestAutomaticNetwork(t *testing.T) {
	home := t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	key, err := profile.ReadKey(home)
	if err != nil {
		t.Fatal(err)
	}
	c := profile.Config{Shares: map[string]profile.Share{"vault": {Path: t.TempDir()}}}
	if !(profile.Config{}).AutomaticNetwork() || !c.AutomaticNetwork() {
		t.Fatal("expected automatic network without manual endpoints")
	}
	if (profile.Config{Listen: []string{"tcp://127.0.0.1:9200"}}).AutomaticNetwork() || (profile.Config{Peers: []string{"tcp://127.0.0.1:9200"}}).AutomaticNetwork() {
		t.Fatal("manual endpoints must override public peers")
	}
	path, err := prepareNetwork(home, key)
	if err != nil {
		t.Fatal(err)
	}
	app, err := ygg.LoadOrInitAppConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Peers) == 0 {
		t.Fatal("missing bootstrap peers")
	}
	cfg, err := ygg.PrepareYggConfig(app)
	if err != nil || !slices.Equal([]byte(cfg.PrivateKey), []byte(key)) {
		t.Fatal("profile identity changed", err)
	}
	if st, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		t.Fatal("cache permissions", err)
	}
	app.Peers = []string{"tcp://127.0.0.1:9200"}
	if err := ygg.SaveJSON(path, app); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareNetwork(home, key); err != nil {
		t.Fatal(err)
	}
	cached, err := ygg.LoadOrInitAppConfig(path)
	if err != nil || !slices.Equal(app.Peers, cached.Peers) {
		t.Fatal("lost saved peers", err)
	}
}

type directProbe struct{ events chan string }

func (p directProbe) AllowDirect(a string) func() {
	p.events <- "allow " + a
	return func() { p.events <- "undo " + a }
}
func (p directProbe) StartDirect(a string) func() {
	p.events <- "start " + a
	return func() { p.events <- "stop " + a }
}

func TestDirectPairLifecycle(t *testing.T) {
	p := directProbe{make(chan string, 32)}
	var up atomic.Bool
	up.Store(true)
	stop := startDirectLinks(p, "b", []string{"a", "c", "d"}, func() []string {
		if up.Load() {
			return []string{"a", "c", "unpaired"}
		}
		return nil
	})
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-p.events:
			if got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("missing", want)
		}
	}
	expect("allow a")
	expect("allow c")
	expect("allow d")
	expect("start c")
	up.Store(false)
	expect("stop c")
	up.Store(true)
	expect("start c")
	stop()
	stop = nil
	expect("stop c")
	expect("undo a")
	expect("undo c")
	expect("undo d")
	if len(p.events) != 0 {
		t.Fatal("unexpected direct link")
	}
}
