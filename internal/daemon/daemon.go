package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/svanichkin/ysync/internal/lang"
	"github.com/svanichkin/ysync/internal/profile"
)

func Lock(home string) (*os.File, error) {
	return profile.Lock(home, "daemon.lock")
}
func running(home string) (bool, error) {
	if _, e := os.Stat(filepath.Join(home, "daemon.lock")); os.IsNotExist(e) {
		return false, nil
	}
	f, e := Lock(home)
	if errors.Is(e, profile.ErrBusy) {
		return true, nil
	}
	if e != nil {
		return false, e
	}
	return false, f.Close()
}
func LogPath(home, ext string) string {
	local := filepath.Join(home, "ysync."+ext)
	// launchd opens stdout and stderr before exec. Desktop and Downloads
	// may be inaccessible even when the interactive terminal has access.
	if runtime.GOOS == "darwin" {
		return local
	}
	if _, err := os.Lstat(local); err == nil {
		return local
	}
	exe, e := os.Executable()
	if e != nil {
		return local
	}
	return filepath.Join(filepath.Dir(exe), "ysync."+ext)
}
func openLog(home, ext string) (*os.File, error) {
	path := LogPath(home, ext)
	f, err := openLogFile(path)
	if errors.Is(err, os.ErrPermission) || profile.Readonly(err) {
		return openLogFile(filepath.Join(home, "ysync."+ext))
	}
	return f, err
}
func openLogFile(path string) (*os.File, error) {
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular log file: %s", path)
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
}
func Run(ctx context.Context, home string) error {
	out, e := openLog(home, "out")
	if e != nil {
		return e
	}
	defer out.Close()
	errs, e := openLog(home, "err")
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
func runDaemon(ctx context.Context, home string, info *log.Logger) (result error) {
	lock, e := Lock(home)
	if e != nil {
		return e
	}
	defer lock.Close()
	// Only the lock owner may interpret or replace a previous run marker.
	marker := filepath.Join(home, "daemon.pid")
	if b, err := os.ReadFile(marker); err == nil {
		if pid, e := strconv.Atoi(string(b)); e == nil {
			info.Printf("previous daemon pid=%d ended without shutdown %s", pid, previousExit(home))
		}
	} else if _, err := os.Stat(filepath.Join(home, "daemon.ready")); err == nil {
		info.Print("previous daemon left stale readiness")
	}
	if err := os.WriteFile(marker, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		return err
	}
	info.Printf("starting pid=%d", os.Getpid())
	os.Remove(filepath.Join(home, "daemon.peers"))
	ready := filepath.Join(home, "daemon.ready")
	stop := filepath.Join(home, "daemon.stop")

	token := rand.Text()
	ctx, cancel := context.WithCancelCause(ctx)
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
					cancel(errors.New("stop requested"))
					return
				}
			}
		}
	}()
	defer func() {
		reason := context.Cause(ctx)
		cancel(nil)
		<-done
		if p := recover(); p != nil {
			info.Printf("panic pid=%d", os.Getpid())
			panic(p)
		}
		if result != nil {
			reason = result
		}
		info.Printf("stopped pid=%d reason=%v", os.Getpid(), reason)
		os.Remove(marker)
	}()
	if err := os.Remove(ready); err != nil && !os.IsNotExist(err) {
		return err
	}
	defer os.Remove(ready)
	if _, err := profile.ReadKey(home); err != nil {
		return err
	}
	return Supervise(ctx, home, info, func(wait bool) error {
		state := token
		if wait {
			state = "waiting:" + token
		}
		return os.WriteFile(ready, []byte(state), 0600)
	})
}
func waitingForSetup(home string) bool {
	b, err := os.ReadFile(filepath.Join(home, "daemon.ready"))
	return err == nil && strings.HasPrefix(string(b), "waiting:")
}

// Stop requests are bound to one launch. Never signal a PID from a stale file.
func Control(home, action string) (string, error) {
	if _, e := profile.ReadKey(home); e != nil {
		return "", e
	}
	if action == "start" || action == "restart" || action == "stop" {
		if state, handled, err := managedControl(home, action); handled || err != nil {
			return state, err
		}
	}
	return directControl(home, action)
}

func directControl(home, action string) (string, error) {
	if action == "status" {
		return daemonState(home)
	}
	if runtime.GOOS != "darwin" {
		on, err := watching(home)
		if err != nil {
			return "", err
		}
		if on {
			switch action {
			case "stop", "restart":
				if err = stopWatch(home); err != nil {
					return "", err
				}
			case "start":
				if active, e := running(home); e != nil || !active {
					return "waiting", e
				}
			}
		}
	}
	active, e := running(home)
	if e != nil {
		return "", e
	}
	switch action {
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
		return "", profile.UsageError("daemon")
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	previous, _ := os.ReadFile(filepath.Join(home, "daemon.ready"))
	// FreeBSD daemon(8) owns the supervisor PID file. Keep retry policy
	// in --watch so a deliberate stop is never restarted by daemon -r.
	if runtime.GOOS == "freebsd" {
		cmd := exec.Command("/usr/sbin/daemon", "-f", "-P", filepath.Join(home, "supervisor.pid"), exe, "-home", home, "--watch")
		if err := cmd.Run(); err != nil {
			return "", err
		}
		return awaitDaemon(home, previous, nil)
	}
	mode := "--watch"
	if runtime.GOOS == "darwin" {
		mode = "--daemon"
	}
	cmd := exec.Command(exe, "-home", home, mode)
	detach(cmd)
	if e = cmd.Start(); e != nil {
		return "", e
	}
	exit := make(chan error, 1)
	go func() { exit <- cmd.Wait() }()
	return awaitDaemon(home, previous, exit)
}

func awaitDaemon(home string, previous []byte, exit <-chan error) (string, error) {
	deadline := time.After(30 * time.Second)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-exit:
			return "", fmt.Errorf(lang.T("DaemonFailed"), e)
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

func supervisedOrRunning(home string) (bool, error) {
	if runtime.GOOS != "darwin" {
		if on, e := watching(home); e != nil || on {
			return on, e
		}
	}
	return running(home)
}
