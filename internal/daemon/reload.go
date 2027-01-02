package daemon

import (
	"context"
	"errors"
	"log"
	"os"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func Supervise(ctx context.Context, home string, info *log.Logger, ready func(bool) error) error {
	home, err := profile.Canonical(home)
	if err != nil {
		return err
	}
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var current *profile.Config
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
		gate, e := profile.Lock(home, "access.lock")
		switch {
		case errors.Is(e, profile.ErrBusy):
			stop()
		case e != nil:
			return e
		default:
			gate.Close()
			next, e := profile.Load(home)
			next.Groups = nil // Exchanged by the running session.
			next.Names = nil  // Local display labels do not affect the running session.
			if e == nil && !reflect.DeepEqual(current, &next) {
				e = next.Validate(home)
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
					if current.AutomaticNetwork() && !notified.Load() {
						if err := publish(true); err != nil {
							return err
						}

						info.Printf("connecting to Yggdrasil pid=%d", os.Getpid())
					}
				}
			}
			if done == nil && time.Now().After(retry) {
				done, cancel, e = startSession(ctx, home, current, info, publish)
				if e != nil && !errors.Is(e, profile.ErrBusy) {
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

func startSession(ctx context.Context, home string, c *profile.Config, info *log.Logger, publish func(bool) error) (<-chan error, context.CancelFunc, error) {
	session, err := profile.Lock(home, "session.lock")
	if err != nil {
		return nil, nil, err
	}
	// A device edit may have completed between the supervisor read and
	// session.lock. Never restart a session with an obsolete grant.
	latest, err := profile.Load(home)
	if err != nil || !reflect.DeepEqual(latest.Shared(), c.Shared()) || !reflect.DeepEqual(latest.Filters(), c.Filters()) {
		session.Close()
		return nil, nil, profile.ErrBusy
	}
	run, cancel := context.WithCancel(ctx)
	result := make(chan error, 1)
	go func() {
		err := engine.RunSession(run, home, c, func() error {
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
