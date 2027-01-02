package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/svanichkin/ysync/internal/profile"
)

// The watcher owns the retry interval as well as the lifetime of its child.
// Stop addresses one generation, including when no worker is alive.
func watching(home string) (bool, error) {
	f, e := profile.Lock(home, "watch.lock")
	if errors.Is(e, profile.ErrBusy) {
		return true, nil
	}
	if e != nil {
		return false, e
	}
	return false, f.Close()
}

func stopWatch(home string) error {
	token, e := os.ReadFile(filepath.Join(home, "watch.ready"))
	if e != nil || len(token) == 0 {
		return errors.New("watcher starting, retry shortly")
	}
	if e = os.WriteFile(filepath.Join(home, "watch.stop"), token, 0600); e != nil {
		return e
	}
	until := time.Now().Add(30 * time.Second)
	for time.Now().Before(until) {
		if on, e := watching(home); e != nil || !on {
			return e
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("watcher shutdown still pending")
}

func Watch(ctx context.Context, home string) error {
	lock, e := profile.Lock(home, "watch.lock")
	if e != nil {
		return e
	}
	defer lock.Close()
	if _, e = profile.ReadKey(home); e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	out, e := openLog(home, "err")
	if e != nil {
		return e
	}
	defer out.Close()
	ready, stop := filepath.Join(home, "watch.ready"), filepath.Join(home, "watch.stop")
	token := rand.Text()
	if e = os.WriteFile(ready, []byte(token), 0600); e != nil {
		return e
	}
	defer os.Remove(ready)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	var exited chan error
	retry := time.After(0)
	done := ctx.Done()
	stopping := false
	for {
		select {
		case <-done:
			stopping = true
			done = nil
		case <-tick.C:
			if b, _ := os.ReadFile(stop); string(b) == token {
				stopping = true
				os.Remove(stop)
			}
		case <-retry:
			retry = nil
			if active, e := running(home); e != nil || active {
				return e
			}
			cmd := exec.Command(exe, "-home", home, "--daemon")
			cmd.Stderr = out
			if e = cmd.Start(); e != nil {
				return e
			}
			exited = make(chan error, 1)
			go func(ch chan error) { ch <- cmd.Wait() }(exited)
		case e := <-exited:
			exited = nil
			if stopping || e == nil {
				return nil
			}
			log.New(out, "watch: ", log.LstdFlags).Printf("%v, retry in 10s", e)
			retry = time.After(10 * time.Second)
		}
		if stopping {
			if exited == nil {
				return nil
			}
			// The child may still be preparing its token.
			if b, _ := os.ReadFile(filepath.Join(home, "daemon.ready")); len(b) > 0 {
				if e = os.WriteFile(filepath.Join(home, "daemon.stop"), b, 0600); e != nil {
					return e
				}
			}
		}
	}
}
