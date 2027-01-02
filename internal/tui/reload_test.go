package tui

import (
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestDaemonReload(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	run := func(args ...string) {
		t.Helper()
		if err := engine.Execute(ctx, home, args); err != nil {
			t.Fatal(args, err)
		}
	}
	run("init")
	if err := profile.InitHome(other); err != nil {
		t.Fatal(err)
	}
	key, err := profile.ReadKey(other)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	uri := "tcp://" + addr
	states := make(chan bool, 32)
	done := make(chan error, 1)
	run("listen", "add", uri)
	go func() {
		done <- daemon.Supervise(ctx, home, log.New(io.Discard, "", 0), func(wait bool) error { states <- wait; return nil })
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	expect := func(wait bool) {
		t.Helper()
		select {
		case got := <-states:
			if got != wait {
				t.Fatalf("waiting=%t want %t", got, wait)
			}
		case <-time.After(6 * time.Second):
			t.Fatal("no state transition")
		}
	}
	expect(false)
	awaitPeerCount(t, home, "● Пиры: 0", [3]int{230, 40, 40})
	func() {
		peer, err := engine.Overlay(key, profile.Config{Peers: []string{uri}})
		if err != nil {
			t.Fatal(err)
		}
		defer peer.Close()
		awaitPeerCount(t, home, "● Пиры: 1", [3]int{40, 200, 70})
	}()
	awaitPeerCount(t, home, "● Пиры: 0", [3]int{230, 40, 40})
	run("share", "vault", t.TempDir())
	expect(false)
	run("share", "docs", t.TempDir())
	expect(false)
	run("rule", "@", "*.md", "ask")
	expect(false)
	run("rule", "docs", "image", "newest")
	expect(false)
	run("policy", "docs", "both")
	expect(false)
	run("exclude", "docs", "private")
	expect(false)
	run("unexclude", "docs", "private")
	expect(false)
	run("device", "add", profile.Address(key))
	expect(false)
	run("device", "remove", profile.Address(key))
	expect(false)
	run("status")
	expect(false)
	c, err := profile.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(home, "config.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	saved := c.Shares
	c.Shares = map[string]profile.Share{}
	if err = profile.Save(home, c); err != nil {
		t.Fatal(err)
	}
	expect(false)
	awaitPeerCount(t, home, "● Пиры: 0", [3]int{230, 40, 40})
	c.Shares = saved
	c.Listen = []string{uri}
	if err = profile.Save(home, c); err != nil {
		t.Fatal(err)
	}
	expect(false)
	run("unshare", "docs")
	expect(false)
	run("unshare", "vault")
	expect(false)
	awaitPeerCount(t, home, "● Пиры: 0", [3]int{230, 40, 40})
}
