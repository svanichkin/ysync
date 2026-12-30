package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var errBusy = errors.New("ysync daemon already running")

func daemonLock(home string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(home, "daemon.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, e
	}
	if e = tryLock(f); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}
func running(home string) (bool, error) {
	if _, e := os.Stat(filepath.Join(home, "daemon.lock")); os.IsNotExist(e) {
		return false, nil
	}
	f, e := daemonLock(home)
	if errors.Is(e, errBusy) {
		return true, nil
	}
	if e != nil {
		return false, e
	}
	return false, f.Close()
}
func logPath(ext string) string {
	exe, e := os.Executable()
	if e != nil {
		panic(e)
	}
	return filepath.Join(filepath.Dir(exe), "ysync."+ext)
}
func openLog(ext string) (*os.File, error) {
	path := logPath(ext)
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular log file: %s", path)
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
}
func daemon(ctx context.Context, home string) error {
	out, e := openLog("out")
	if e != nil {
		return e
	}
	defer out.Close()
	errs, e := openLog("err")
	if e != nil {
		return e
	}
	defer errs.Close()
	log.SetOutput(errs)
	log.SetFlags(log.LstdFlags)
	defer log.SetOutput(os.Stderr)
	info := log.New(out, "", log.LstdFlags)
	err := runDaemon(ctx, home, info)
	if err != nil {
		log.Print(err)
	}
	return err
}
func runDaemon(ctx context.Context, home string, info *log.Logger) error {
	lock, e := daemonLock(home)
	if e != nil {
		return e
	}
	defer lock.Close()
	ready := filepath.Join(home, "daemon.ready")
	stop := filepath.Join(home, "daemon.stop")
	if err := os.Remove(ready); err != nil && !os.IsNotExist(err) {
		return err
	}
	defer os.Remove(ready)
	token := rand.Text()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if b, e := os.ReadFile(stop); e == nil && strings.TrimPrefix(string(b), "waiting:") == token {
					os.Remove(stop)
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-done; info.Print("stopped") }()
	if _, err := readKey(home); err != nil {
		return err
	}
	c, err := load(home)
	if err != nil {
		return err
	}
	if err = c.validate(home); err != nil {
		return err
	}
	if c.waitingForSetup() {
		// No index or network is held while the user configures a fresh profile.
		if err = os.WriteFile(ready, []byte("waiting:"+token), 0600); err != nil {
			return err
		}
		info.Printf("waiting for folders and network pid=%d", os.Getpid())
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for c.waitingForSetup() {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				c, err = load(home)
				if err != nil {
					return err
				}
			}
		}
	}
	return command(ctx, home, []string{"start"}, func() error {
		if err := os.WriteFile(ready, []byte(token), 0600); err != nil {
			return err
		}
		info.Printf("ready pid=%d", os.Getpid())
		return nil
	})
}
func (c config) waitingForSetup() bool { return len(c.Shares) == 0 || len(c.Peers)+len(c.Listen) == 0 }
func waitingForSetup(home string) bool {
	b, err := os.ReadFile(filepath.Join(home, "daemon.ready"))
	return err == nil && strings.HasPrefix(string(b), "waiting:")
}

// Stop requests are bound to one launch. Never signal a PID from a stale file.
func control(home, action string) (string, error) {
	if _, e := readKey(home); e != nil {
		return "", e
	}
	active, e := running(home)
	if e != nil {
		return "", e
	}
	switch action {
	case "status":
		if active {
			if waitingForSetup(home) {
				return "waiting", nil
			}
			return "running", nil
		}
		return "stopped", nil
	case "stop", "restart":
		if active {
			token, e := os.ReadFile(filepath.Join(home, "daemon.ready"))
			if e != nil || len(token) == 0 {
				return "", errors.New("daemon is starting or stopping, retry shortly")
			}
			if e = os.WriteFile(filepath.Join(home, "daemon.stop"), token, 0600); e != nil {
				return "", e
			}
			until := time.Now().Add(30 * time.Second)
			for active {
				if time.Now().After(until) {
					return "", errors.New("shutdown still pending")
				}
				time.Sleep(100 * time.Millisecond)
				active, e = running(home)
				if e != nil {
					return "", e
				}
			}
		}
		if action == "stop" {
			return "stopped", nil
		}
	case "start":
		if active {
			if waitingForSetup(home) {
				return "waiting", nil
			}
			return "running", nil
		}
	default:
		return "", usage("daemon")
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	previous, _ := os.ReadFile(filepath.Join(home, "daemon.ready"))
	cmd := exec.Command(exe, "-home", home, "--daemon")
	detach(cmd)
	if e = cmd.Start(); e != nil {
		return "", e
	}
	exit := make(chan error, 1)
	go func() { exit <- cmd.Wait() }()
	deadline := time.After(30 * time.Second)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-exit:
			return "", fmt.Errorf("Демон не запущен (%v) · Демон → Журналы", e)
		case <-deadline:
			return "", errors.New("startup still pending, check daemon status")
		case <-tick.C:
			if b, e := os.ReadFile(filepath.Join(home, "daemon.ready")); e == nil && len(b) > 0 && string(b) != string(previous) {
				if active, _ := running(home); active {
					if waitingForSetup(home) {
						return "waiting", nil
					}
					return "running", nil
				}
			}
		}
	}
}
