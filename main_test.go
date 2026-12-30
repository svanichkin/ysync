package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/yggsync/folder"
)

func TestSelection(t *testing.T) {
	s := share{Include: []string{"media/photos"}, Exclude: []string{"media/photos/private"}}
	for _, tc := range []struct {
		k         string
		dir, skip bool
	}{
		{"media", true, false}, {"media", false, true}, {"media/photos/x", false, false}, {"media/photos2", true, true}, {"media/photos/private/p", false, true}, {"documents", true, true},
	} {
		if s.skip(tc.k, tc.dir) != tc.skip {
			t.Error(tc.k)
		}
	}
	c := config{Shares: map[string]share{"v": s}}
	if err := c.edit("exclude", []string{"v", "media/photos"}); err != nil {
		t.Fatal(err)
	}
	if !c.Shares["v"].skip("documents", true) {
		t.Fatal("last exclusion exposed unrelated data")
	}
	for _, bad := range []string{"", ".", "../a", "/root", "a/../b", "a/*", ".yggsync/id"} {
		if _, e := rulePath(bad); e == nil {
			t.Error(bad)
		}
	}
	if (share{Policy: "auto"}).rule("p.JPG") != folder.KeepBoth || (share{Policy: "auto"}).rule("a.md") != folder.Ask {
		t.Fatal("wrong conflict policy")
	}
}

func TestConfig(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	run := func(a ...string) error { return execute(t.Context(), home, a) }
	if e := run("init"); e != nil {
		t.Fatal(e)
	}
	if run("init") == nil {
		t.Fatal("reinitialized identity")
	}
	if run("share", "secrets", home) == nil {
		t.Fatal("shared identity")
	}
	if e := run("share", "vault", root, "media/**"); e != nil {
		t.Fatal(e)
	}
	if run("share", "again", root) == nil {
		t.Fatal("overlap")
	}
	if run("policy", "vault", "bogus") == nil {
		t.Fatal("invalid policy")
	}
	c, e := load(home)
	if e != nil || c.Shares["vault"].Policy != "auto" {
		t.Fatal(c, e)
	}
	if e = run("only", "vault", "documents"); e != nil {
		t.Fatal(e)
	}
	c, e = load(home)
	if e != nil || !c.Shares["vault"].skip("media", true) {
		t.Fatal(c, e)
	}
}

func TestLoopback(t *testing.T) {
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	x, z, docs := t.TempDir(), t.TempDir(), t.TempDir()
	run := func(h string, args ...string) {
		t.Helper()
		if err := execute(t.Context(), h, args); err != nil {
			t.Fatal(err)
		}
	}
	run(a, "init")
	run(b, "init")
	run(c, "init")
	pairs := [][2]string{{a, b}, {b, a}, {a, c}, {c, a}, {b, c}, {c, b}}
	for _, pair := range pairs {
		key, err := readKey(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		run(pair[0], "device", "add", address(key))
	}
	keyC, err := readKey(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveName(c, address(keyC), "", "Мой ноутбук"); err != nil {
		t.Fatal(err)
	}
	run(a, "share", "vault", x)
	run(b, "share", "vault", z, "media")
	run(c, "share", "vault", docs, "documents")
	for _, pair := range pairs {
		key, err := readKey(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		run(pair[0], "device", "allow", address(key), "vault")
	}
	privateA, privateB, privateC := t.TempDir(), t.TempDir(), t.TempDir()
	run(a, "share", "private", privateA)
	run(b, "share", "private", privateB)
	run(c, "share", "private", privateC)
	for _, pair := range [][2]string{{a, b}, {b, a}, {c, a}, {c, b}} {
		key, err := readKey(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		run(pair[0], "device", "allow", address(key), "private")
	}
	if err := os.WriteFile(filepath.Join(privateA, "secret"), []byte("ab"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(privateC, "other"), []byte("c"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"media", "documents"} {
		if err := os.Mkdir(filepath.Join(x, p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(x, p, "file"), []byte(p), 0600); err != nil {
			t.Fatal(err)
		}
	}
	keyB, err := readKey(b)
	if err != nil {
		t.Fatal(err)
	}
	run(a, "device", "exclude", address(keyB), "private", "skip")
	if err := os.WriteFile(filepath.Join(privateA, "skip"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	uri := "tcp://" + ln.Addr().String()
	ln.Close()
	run(a, "listen", "add", uri)
	run(b, "peer", "add", uri)
	run(c, "peer", "add", uri)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	done := make(chan error, 2)
	for _, h := range []string{a, c} {
		go func() { done <- command(ctx, h, []string{"start"}, os.Stdout, nil, func() error { return nil }) }()
	}
	defer func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}()
	await := func(file, want string) {
		t.Helper()
		for {
			data, err := os.ReadFile(file)
			if err == nil && string(data) == want {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("waiting for %q in %s: got %q (%v)", want, file, data, err)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	await(filepath.Join(docs, "documents", "file"), "documents")
	connected := entry{key: "peer:" + address(keyC), name: "Ноутбук"}
	offline := entry{key: "peer:" + address(keyB), name: "Телефон"}
	deadline := time.Now().Add(6 * time.Second)
	for {
		snapshot := readDiagnostics(a, true)
		connected.showConnection(snapshot)
		offline.showConnection(snapshot)
		cfgA, err := load(a)
		if err != nil {
			t.Fatal(err)
		}
		if cfgA.Names[address(keyC)] == "Мой ноутбук" && connected.tone == [3]int{40, 200, 70} && offline.tone == [3]int{230, 40, 40} {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("unexpected device status: %+v name=%q", snapshot, cfgA.Names[address(keyC)])
		}
		time.Sleep(50 * time.Millisecond)
	}
	if connected.label() != "● Ноутбук" || offline.label() != "● Телефон" {
		t.Fatal("device labels")
	}
	if err := os.WriteFile(filepath.Join(docs, "documents", "file"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	await(filepath.Join(x, "documents", "file"), "changed")
	if _, err := os.Stat(filepath.Join(docs, "media")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("media leaked: %v", err)
	}
	if err := execute(ctx, b, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(z, "media", "file")); err != nil || string(data) != "media" {
		t.Fatalf("missing subscribed file: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(z, "documents")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("filter: %v", err)
	}
	await(filepath.Join(privateB, "secret"), "ab")
	for _, p := range []string{filepath.Join(privateB, "skip"), filepath.Join(privateC, "secret"), filepath.Join(privateA, "other"), filepath.Join(privateB, "other")} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected exchange %s: %v", p, err)
		}
	}
	run(b, "verify")
}

func TestNamesWithoutFolders(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	a, b := t.TempDir(), t.TempDir()
	initDevice := func(home, name string) string {
		t.Helper()
		if err := initHome(home); err != nil {
			t.Fatal(err)
		}
		key, err := readKey(home)
		if err != nil {
			t.Fatal(err)
		}
		addr := address(key)
		if err := saveName(home, addr, "", name); err != nil {
			t.Fatal(err)
		}
		return addr
	}
	aa, bb := initDevice(a, "alien"), initDevice(b, "mtslink")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	uri := "tcp://" + ln.Addr().String()
	ln.Close()
	run := func(home string, args ...string) {
		t.Helper()
		if err := execute(ctx, home, args); err != nil {
			t.Fatal(err)
		}
	}
	run(a, "device", "add", bb)
	run(b, "device", "add", aa)
	learnDeviceName(a, bb, "Старое имя")
	run(a, "listen", "add", uri)
	run(b, "peer", "add", uri)
	done := make(chan error, 2)
	for _, home := range []string{a, b} {
		go func() { done <- command(ctx, home, []string{"start"}, os.Stdout, nil, func() error { return nil }) }()
	}
	defer func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}()
	for {
		ca, e := load(a)
		if e != nil {
			t.Fatal(e)
		}
		cb, e := load(b)
		if e != nil {
			t.Fatal(e)
		}
		if ca.Names[bb] == "mtslink" && cb.Names[aa] == "alien" {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("missing names", ca.Names[bb], cb.Names[aa])
		case <-time.After(50 * time.Millisecond):
		}
	}
}
