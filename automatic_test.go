package main

import (
	"github.com/svanichkin/ygg"
	"os"
	"runtime"
	"slices"
	"testing"
)

func TestAutomaticNetwork(t *testing.T) {
	home := t.TempDir()
	if err := initHome(home); err != nil {
		t.Fatal(err)
	}
	key, err := readKey(home)
	if err != nil {
		t.Fatal(err)
	}
	c := config{Shares: map[string]share{"vault": {Path: t.TempDir()}}}
	if !(config{}).automaticNetwork() || !c.automaticNetwork() {
		t.Fatal("expected automatic network without manual endpoints")
	}
	if (config{Listen: []string{"tcp://127.0.0.1:9200"}}).automaticNetwork() || (config{Peers: []string{"tcp://127.0.0.1:9200"}}).automaticNetwork() {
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
