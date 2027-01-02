package profile

import (
	"context"
	"errors"
	y "github.com/svanichkin/yggsync"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func loadTestConfig(t *testing.T, h string) Config {
	t.Helper()
	c, e := Load(h)
	mustOK(t, e)
	return c
}
func TestProfileIdentityAndEdits(t *testing.T) {
	h := t.TempDir()
	if _, e := ReadKey(h); e == nil {
		t.Fatal("missing key")
	}
	mustOK(t, InitHome(h))
	key, e := ReadKey(h)
	mustOK(t, e)
	if InitHome(h) == nil {
		t.Fatal("overwrote identity")
	}
	k, e := ReadKey(h)
	mustOK(t, e)
	if !key.Equal(k) {
		t.Fatal("key changed")
	}
	addr := Address(k)
	LearnDeviceName(h, addr, "  ноутбук  ")
	for _, bad := range []string{"", "\n", "a\tb", "200::1", strings.Repeat("я", 65)} {
		LearnDeviceName(h, addr, bad)
	}
	if SaveName(h, addr, "old", "new") == nil {
		t.Fatal("stale edit")
	}
	mustOK(t, SaveName(h, addr, "ноутбук", "new"))
	mustOK(t, SaveName(h, addr, "new", ""))
	if loadTestConfig(t, h).Names[addr] != "" || Clean("x\ry\t") != "x y " {
		t.Fatal("name")
	}
	dir := t.TempDir()
	for _, a := range [][]string{{"share", "docs", dir}, {"only", "docs", "one"}, {"exclude", "docs", "cache"}, {"unexclude", "docs", "cache"}, {"policy", "docs", "ask"}, {"rule", "docs", "text", "merge"}, {"rule", "@", "text", "ask"}, {"rule", "@", "text", "reset"}} {
		mustOK(t, ApplyEdit(t.Context(), h, a[0], a[1:]))
	}
	for _, a := range [][]string{{"share", "docs", dir}, {"rule", "bad", "text", "ask"}, {"rule", "docs", "text", "bogus"}, {"peer", "add", "tcp://localhost:0"}, {"exclude", "docs", "../escape"}, {"only", "missing"}, {"policy", "docs", "invalid"}} {
		if ApplyEdit(t.Context(), h, a[0], a[1:]) == nil {
			t.Fatal(a)
		}
	}
	s := loadTestConfig(t, h).Shares["docs"]
	if len(s.Exclude) != 0 || !slices.Equal(s.Include, []string{"one"}) || s.Rules["text"] != "merge" {
		t.Fatal(s)
	}
	mustOK(t, os.WriteFile(filepath.Join(h, "identity"), []byte("short"), 0600))
	if _, e := ReadKey(h); e == nil {
		t.Fatal("short key")
	}
	for _, bad := range []string{"{} {}", "{", "{\"unknown\":1}"} {
		mustOK(t, os.WriteFile(filepath.Join(h, "config.json"), []byte(bad), 0600))
		if _, e := Load(h); e == nil {
			t.Fatal(bad)
		}
	}
}
func TestEndpointsAndAutomaticMode(t *testing.T) {
	for _, bad := range []string{"tcp://a:0", "tls://a:65536", "tcp://:80", "tcp://foo", "tls://a:b", "tls://foo:1/z", "tls://a@b:1", "udp://a:1", "%"} {
		if _, e := Endpoint(bad); e == nil {
			t.Fatal(bad)
		}
	}
	var c Config
	for _, cmd := range []string{"listen", "peer"} {
		for _, raw := range []string{"tcp://[::1]:1", "tls://host:65535"} {
			_, e := Endpoint(raw)
			mustOK(t, e)
			for range 2 {
				mustOK(t, c.Edit(cmd, []string{"add", raw}))
			}
			if c.AutomaticNetwork() || len(c.Listen)+len(c.Peers) != 1 {
				t.Fatal(c)
			}
			mustOK(t, c.Edit(cmd, []string{"remove", raw}))
			if !c.AutomaticNetwork() {
				t.Fatal(c)
			}
		}
	}
}
func TestInterruptedIndexAcquisition(t *testing.T) {
	h := t.TempDir()
	lock, e := Lock(h, "session.lock")
	mustOK(t, e)
	defer lock.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = AcquireIndex(ctx, h); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	access, e := Lock(h, "access.lock")
	mustOK(t, e)
	access.Close()
}
func TestReconnectingDeviceCannotRecoverGrants(t *testing.T) {
	h := t.TempDir()
	mustOK(t, InitHome(h))
	key, e := ReadKey(h)
	mustOK(t, e)
	cfg := y.Config{Key: key, Address: Address(key), Dir: filepath.Join(h, "state")}
	ConfigureCatalog(t.Context(), h, cfg.Address, &cfg)
	n, e := y.Open(cfg)
	mustOK(t, e)
	defer n.Close()
	const peer = "200::1"
	do := func(ok bool, a ...string) {
		t.Helper()
		if e := EditDevice(t.Context(), h, n, a); (e == nil) != ok {
			t.Fatal(a, e)
		}
	}
	do(false, "add", cfg.Address)
	do(false, "add", "127.0.0.1")
	do(false, "add", "200::1%en0")
	do(true, "add", peer)
	do(true, "add", peer)
	peers, e := SavedDevices(h)
	mustOK(t, e)
	if !slices.Equal(peers, []string{peer}) {
		t.Fatal(peers)
	}
	if host, e := os.Hostname(); e == nil && DefaultDeviceName() != Clean(strings.TrimSuffix(host, ".local")) {
		t.Fatal("unexpected default name")
	}
	gid := NewSyncID()
	mustOK(t, EditGroup(h, peer, gid, "", "Group"))
	if EditGroup(h, peer, gid, "", "overwrite") == nil || EditGroup(h, peer, NewSyncID(), "", "GROUP") == nil {
		t.Fatal("duplicate group")
	}
	dir, e := Canonical(t.TempDir())
	mustOK(t, e)
	do(true, "bind", peer, "docs", gid, dir, "")
	do(true, "exclude", peer, "docs", "draft", dir)
	do(false, "replace-exclusion", peer, "docs", "secret", dir, "missing")
	do(true, "replace-exclusion", peer, "docs", "secret", dir, "draft")
	if !slices.Equal(loadTestConfig(t, h).Filters()["docs"][peer], []string{"secret"}) {
		t.Fatal("filter")
	}
	do(true, "unexclude", peer, "docs", "secret")
	next, e := Canonical(t.TempDir())
	mustOK(t, e)
	do(true, "repath", peer, "docs", gid, dir, next, peer)
	do(false, "repath", peer, "docs", gid, dir, dir, peer)
	stop := WatchCatalog(t.Context(), h, n)
	stop()
	before := cfg.Metadata(peer)
	do(true, "remove-group", peer, gid)
	cfg.OnMetadata(peer, before)
	c := loadTestConfig(t, h)
	if !c.Groups[peer][gid].Deleted || len(c.Shared()["docs"]) != 0 {
		t.Fatal("revived group")
	}
	do(true, "allow", peer, "docs")
	do(true, "deny", peer, "docs")
	do(true, "allow", peer, "docs")
	do(true, "remove", peer)
	do(true, "add", peer)
	c = loadTestConfig(t, h)
	if len(c.Groups[peer]) != 0 || len(c.Shared()["docs"]) != 0 {
		t.Fatal("restored grants")
	}
	if e := Unshare(t.Context(), h, n, []string{"docs", dir}); e == nil {
		t.Fatal("accepted old path")
	}
	next = filepath.Join(next, filepath.Base(dir))
	mustOK(t, Unshare(t.Context(), h, n, []string{"docs", next}))
	if _, e := os.Stat(next); e != nil {
		t.Fatal(e)
	}
}
func TestRemoteCatalogValidation(t *testing.T) {
	h := t.TempDir()
	mustOK(t, InitHome(h))
	merge := func(s string) error { return MergeCatalog(t.Context(), h, "self", "peer", []byte(s)) }
	for _, bad := range []string{"{", strings.Repeat(" ", maxCatalogBytes+1), `{"g":{"Title":"bad","Writer":"foreign","Revision":1}}`, `{"g":{"Title":"../","Writer":"peer","Revision":1}}`, `{"g":{"deleted":true,"folders":{"x":"X"}}}`} {
		if merge(bad) == nil {
			t.Fatal("invalid catalog accepted")
		}
	}
	mustOK(t, merge(`{"g":{"title":"new","revision":2,"writer":"peer","folders":{"doc":"Notes"}}}`))
	mustOK(t, merge(`{"g":{"title":"old","revision":1,"writer":"peer"}}`))
	c := loadTestConfig(t, h)
	if c.Groups["peer"]["g"].Title != "new" || len(c.Shares) != 0 {
		t.Fatal(c)
	}
	mustOK(t, merge(`{"g":{"deleted":true}}`))
	mustOK(t, merge(`{"g":{"title":"again","revision":3,"writer":"peer"}}`))
	if !loadTestConfig(t, h).Groups["peer"]["g"].Deleted {
		t.Fatal("revived group")
	}
}

func TestMalformedEditReportsCommand(t *testing.T) {
	for _, cmd := range []string{"peer", "listen", "rule", "share", "policy"} {
		var c Config
		err := c.Edit(cmd, nil)
		if err == nil || !strings.Contains(err.Error(), cmd) || !strings.Contains(err.Error(), "ysync help") {
			t.Errorf("%s: missing usage hint: %v", cmd, err)
		}
	}
}
