package engine

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/svanichkin/ysync/internal/profile"
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestPeerReportLifecycle(t *testing.T) {
	if n := ActivePeers([]core.PeerInfo{{Up: true, Key: []byte{1}}, {Up: false, Key: []byte{2}}, {Up: true}}); n != 1 {
		t.Fatal(n)
	}
	h := t.TempDir()
	path := filepath.Join(h, "daemon.peers")
	synctest.Test(t, func(t *testing.T) {
		var count atomic.Int32
		stop := ReportPeers(h, func() int { return int(count.Load()) }, func() []string { return []string{"phone"} })
		check := func() os.FileInfo {
			b, e := os.ReadFile(path)
			var d Diagnostics
			if e != nil || json.Unmarshal(b, &d) != nil || d.Peers != int(count.Load()) || len(d.Online) != 1 || d.Online[0] != "phone" {
				t.Fatal(d, e)
			}
			st, e := os.Stat(path)
			if e != nil {
				t.Fatal(e)
			}
			return st
		}
		first := check()
		time.Sleep(PeerInterval + 1)
		synctest.Wait()
		if !os.SameFile(first, check()) {
			t.Fatal("rewrote unchanged status")
		}
		count.Store(3)
		time.Sleep(PeerInterval + 1)
		synctest.Wait()
		check()
		stop()
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Fatal(e)
		}
	})
}
func TestLocalSessionHistoryAndCleanup(t *testing.T) {
	h := t.TempDir()
	dir := t.TempDir()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(profile.InitHome(h))
	check(profile.ApplyEdit(t.Context(), h, "share", []string{"docs", dir}))
	check(os.WriteFile(filepath.Join(dir, "note"), []byte("file"), 0600))
	cfg, e := profile.Load(h)
	check(e)
	cfg.Peers = []string{"tcp://127.0.0.1:1"}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ready := false
	check(RunSession(ctx, h, &cfg, func() error {
		if _, e := os.Stat(filepath.Join(h, "daemon.peers")); e != nil {
			return e
		}
		ready = true
		cancel()
		return nil
	}))
	if !ready {
		t.Fatal("not ready")
	}
	if _, e := os.Stat(filepath.Join(h, "daemon.peers")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	changes := []Change{}
	visit := func(c Change) { changes = append(changes, c) }
	last, e := WalkChanges(t.Context(), h, "docs", nil, visit)
	check(e)
	if len(changes) != 1 || changes[0].Path != "note" || changes[0].Kind != Added {
		t.Fatal(changes)
	}
	check(os.Remove(filepath.Join(dir, "note")))
	check(Execute(t.Context(), h, []string{"status"}))
	changes = nil
	_, e = WalkChanges(t.Context(), h, "docs", &last, visit)
	check(e)
	if len(changes) != 1 {
		t.Fatal("snapshot moved", changes)
	}
	changes = nil
	_, e = WalkChanges(t.Context(), h, "docs", nil, visit)
	check(e)
	if len(changes) != 2 || changes[1].Kind != Deleted {
		t.Fatal(changes)
	}
	if _, e = WalkChanges(ctx, h, "docs", nil, visit); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestFinderCacheIsolation(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Finder")
	}
	t.Setenv("HOME", t.TempDir())
	h := t.TempDir()
	if _, e := FinderSetting(h, "enable"); e == nil {
		t.Fatal("missing identity")
	}
	if e := profile.InitHome(h); e != nil {
		t.Fatal(e)
	}
	path, e := badgePath(h)
	if e != nil {
		t.Fatal(e)
	}
	other, e := badgePath(t.TempDir())
	if e != nil || path == other {
		t.Fatal(path, other, e)
	}
	for _, a := range []string{"enable", "status"} {
		if on, e := FinderSetting(h, a); e != nil || !on {
			t.Fatal(a, e)
		}
	}
	if e = publishSnapshot(path, badgeSnapshot{Updated: 12}); e != nil {
		t.Fatal(e)
	}
	if publishSnapshot(path, make(chan int)) == nil {
		t.Fatal("unsupported snapshot")
	}
	b, e := os.ReadFile(path)
	var s badgeSnapshot
	if e != nil || json.Unmarshal(b, &s) != nil || s.Updated != 12 {
		t.Fatal(e, s)
	}
	for _, a := range []string{"disable", "disable", "status"} {
		if on, e := FinderSetting(h, a); e != nil || on {
			t.Fatal(a, e)
		}
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}

func TestCommandsRejectInvalidArguments(t *testing.T) {
	h := t.TempDir()
	if err := profile.InitHome(h); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"unknown"}, {"verify"}, {"history", "extra"}, {"resolve", "missing"}, {"conflicts", "a", "b"}, {"device", "add", "bad"}, {"start", "extra"}, {"sync", "extra"}} {
		if err := Execute(t.Context(), h, args); err == nil {
			t.Fatal(args)
		}
	}
	if err := Execute(t.Context(), h, []string{"share", "docs", t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"verify"}, {"history"}, {"conflicts", "docs"}, {"device", "list"}} {
		if err := Execute(t.Context(), h, args); err != nil {
			t.Fatal(args, err)
		}
	}
	for _, args := range [][]string{{"conflicts", "absent"}, {"resolve", "docs", "missing", "later"}} {
		if err := Execute(t.Context(), h, args); err == nil {
			t.Fatal(args)
		}
	}
}

func TestScanWaitKeepsPeerReport(t *testing.T) {
	home := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		var denied atomic.Pointer[string]
		stop := reportPeers(home, func() int { return 3 }, func() []string { return nil }, denied.Load)
		defer stop()
		check := func(want bool) {
			t.Helper()
			time.Sleep(PeerInterval + 1)
			synctest.Wait()
			b, e := os.ReadFile(filepath.Join(home, "daemon.peers"))
			var d Diagnostics
			if e != nil || json.Unmarshal(b, &d) != nil || d.Peers != 3 || (d.DeniedFolder == "docs") != want || !want && d.DeniedFolder != "" {
				t.Fatal(d, e)
			}
		}
		calls := 0
		done := make(chan error, 1)
		go func() {
			done <- scanWhenReadable(t.Context(), "docs", func(context.Context) error {
				calls++
				if calls == 1 {
					return &os.PathError{Op: "open", Path: "docs", Err: os.ErrPermission}
				}
				return nil
			}, &denied)
		}()
		synctest.Wait()
		check(true)
		if e := <-done; e != nil || calls != 2 {
			t.Fatal(e, calls)
		}
		check(false)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if e := scanWhenReadable(ctx, "docs", func(context.Context) error { return os.ErrPermission }, &denied); !errors.Is(e, context.Canceled) || denied.Load() != nil {
			t.Fatal(e)
		}
		if e := scanWhenReadable(t.Context(), "docs", func(context.Context) error { return os.ErrNotExist }, &denied); !errors.Is(e, os.ErrNotExist) {
			t.Fatal(e)
		}
	})
}
