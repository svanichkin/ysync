package tui

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestLoopback(t *testing.T) {
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	x, z, docs := t.TempDir(), t.TempDir(), t.TempDir()
	run := func(h string, args ...string) {
		t.Helper()
		if err := engine.Execute(t.Context(), h, args); err != nil {
			t.Fatal(err)
		}
	}
	run(a, "init")
	run(b, "init")
	run(c, "init")
	pairs := [][2]string{{a, b}, {b, a}, {a, c}, {c, a}, {b, c}, {c, b}}
	for _, pair := range pairs {
		key, err := profile.ReadKey(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		run(pair[0], "device", "add", profile.Address(key))
	}
	keyC, err := profile.ReadKey(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := profile.SaveName(c, profile.Address(keyC), "", "Мой ноутбук"); err != nil {
		t.Fatal(err)
	}
	run(a, "share", "vault", x)
	run(b, "share", "vault", z, "media")
	run(c, "share", "vault", docs, "documents")
	for _, pair := range pairs {
		key, err := profile.ReadKey(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		run(pair[0], "device", "allow", profile.Address(key), "vault")
	}
	privateA, privateB, privateC := t.TempDir(), t.TempDir(), t.TempDir()
	run(a, "share", "private", privateA)
	run(b, "share", "private", privateB)
	run(c, "share", "private", privateC)
	for _, pair := range [][2]string{{a, b}, {b, a}, {c, a}, {c, b}} {
		key, err := profile.ReadKey(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		run(pair[0], "device", "allow", profile.Address(key), "private")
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
	keyB, err := profile.ReadKey(b)
	if err != nil {
		t.Fatal(err)
	}
	run(a, "device", "exclude", profile.Address(keyB), "private", "skip")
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
		go func() { done <- engine.RunSession(ctx, h, nil, func() error { return nil }) }()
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
	connected := entry{key: "peer:" + profile.Address(keyC), name: "Ноутбук"}
	offline := entry{key: "peer:" + profile.Address(keyB), name: "Телефон"}
	deadline := time.Now().Add(6 * time.Second)
	for {
		snapshot := daemon.ReadDiagnostics(a, true)
		connected.showConnection(snapshot)
		offline.showConnection(snapshot)
		cfgA, err := profile.Load(a)
		if err != nil {
			t.Fatal(err)
		}
		if cfgA.Names[profile.Address(keyC)] == "Мой ноутбук" && connected.tone == [3]int{40, 200, 70} && offline.tone == [3]int{230, 40, 40} {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("unexpected device status: %+v name=%q", snapshot, cfgA.Names[profile.Address(keyC)])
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
	if err := engine.Execute(ctx, b, []string{"sync"}); err != nil {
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
		if err := profile.InitHome(home); err != nil {
			t.Fatal(err)
		}
		key, err := profile.ReadKey(home)
		if err != nil {
			t.Fatal(err)
		}
		addr := profile.Address(key)
		if err := profile.SaveName(home, addr, "", name); err != nil {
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
		if err := engine.Execute(ctx, home, args); err != nil {
			t.Fatal(err)
		}
	}
	run(a, "device", "add", bb)
	run(b, "device", "add", aa)
	profile.LearnDeviceName(a, bb, "Старое имя")
	run(a, "listen", "add", uri)
	run(b, "peer", "add", uri)
	done := make(chan error, 2)
	for _, home := range []string{a, b} {
		go func() {
			done <- engine.RunSession(ctx, home, nil, func() error { return nil })
		}()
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
		ca, e := profile.Load(a)
		if e != nil {
			t.Fatal(e)
		}
		cb, e := profile.Load(b)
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
