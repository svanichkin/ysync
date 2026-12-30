package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"sync/atomic"
	"time"
)

// Metadata callbacks and interactive edits share the config. Wait for a
// concurrent write, but bound the wait on the terminal event loop.
func configWriteLock(home string) (*os.File, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return waitLock(ctx, home, "config.lock")
}

func waitLock(ctx context.Context, home, name string) (*os.File, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		f, err := profileLock(home, name)
		if !errors.Is(err, errBusy) {
			return f, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for %s: %w", name, ctx.Err())
		case <-time.After(40 * time.Millisecond):
		}
	}
}

// Holding access.lock asks the daemon to yield. session.lock is released
// only after all folders, the node and transport have closed. Both locks
// are released by the OS if the requesting process dies.
func acquireIndex(ctx context.Context, home string) (func(), error) {
	access, err := waitLock(ctx, home, "access.lock")
	if err != nil {
		return nil, err
	}
	session, err := waitLock(ctx, home, "session.lock")
	if err != nil {
		access.Close()
		return nil, err
	}
	return func() { session.Close(); access.Close() }, nil
}

func supervise(ctx context.Context, home string, info *log.Logger, ready func(bool) error) error {
	home, err := canonical(home)
	if err != nil {
		return err
	}
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var current *config
	var done <-chan error
	var cancel context.CancelFunc
	stop := func() {
		if done == nil {
			return
		}
		cancel()
		if e := <-done; e != nil && !errors.Is(e, context.Canceled) {
			log.Printf("session close: %v", e)
		}
		done = nil
	}
	defer stop()
	var reported string
	var retry time.Time
	var notified atomic.Bool
	publish := func(wait bool) error {
		if e := ready(wait); e != nil {
			return e
		}
		notified.Store(true)
		return nil
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		gate, e := profileLock(home, "access.lock")
		switch {
		case errors.Is(e, errBusy):
			stop()
		case e != nil:
			return e
		default:
			gate.Close()
			next, e := load(home)
			next.Groups = nil // Exchanged by the running session.
			next.Names = nil  // Local display labels do not affect the running session.
			if e == nil && !reflect.DeepEqual(current, &next) {
				e = next.validate(home)
			}
			if e != nil {
				if current == nil {
					return e
				}
				if reported != e.Error() {
					log.Printf("config ignored: %v", e)
					reported = e.Error()
				}
			} else {
				reported = ""
				if !reflect.DeepEqual(current, &next) {
					stop()
					current = &next
					retry = time.Time{}
					// Automatic peer discovery can take longer than the launcher timeout.
					if current.automaticNetwork() && !notified.Load() {
						if err := publish(true); err != nil {
							return err
						}

						info.Printf("connecting to Yggdrasil pid=%d", os.Getpid())
					}
				}
			}
			if done == nil && time.Now().After(retry) {
				done, cancel, e = startSession(ctx, home, current, info, publish)
				if e != nil && !errors.Is(e, errBusy) {
					return e
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		case e := <-done:
			cancel()
			done = nil
			if ctx.Err() != nil {
				return nil
			}
			if e == nil {
				e = errors.New("sync session ended")
			}
			if !notified.Load() {
				return e
			}
			log.Printf("session unavailable: %v", e)
			if err := publish(true); err != nil {
				return err
			}
			retry = time.Now().Add(5 * time.Second)
		}
	}
}

func startSession(ctx context.Context, home string, c *config, info *log.Logger, publish func(bool) error) (<-chan error, context.CancelFunc, error) {
	session, err := profileLock(home, "session.lock")
	if err != nil {
		return nil, nil, err
	}
	// A device edit may have completed between the supervisor read and
	// session.lock. Never restart a session with an obsolete grant.
	latest, err := load(home)
	if err != nil || !reflect.DeepEqual(latest.shared(), c.shared()) || !reflect.DeepEqual(latest.filters(), c.filters()) {
		session.Close()
		return nil, nil, errBusy
	}
	run, cancel := context.WithCancel(ctx)
	result := make(chan error, 1)
	go func() {
		err := command(run, home, []string{"start"}, os.Stdout, c, func() error {
			if err := publish(false); err != nil {
				return err
			}
			info.Printf("ready pid=%d folders=%d", os.Getpid(), len(c.Shares))
			return nil
		})
		result <- errors.Join(err, session.Close())
	}()
	return result, cancel, nil
}
