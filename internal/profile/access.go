package profile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Metadata callbacks and interactive edits share the config. Wait for a
// concurrent write, but bound the wait on the terminal event loop.
func configWriteLock(home string) (*os.File, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return WaitLock(ctx, home, "config.lock")
}

func WaitLock(ctx context.Context, home, name string) (*os.File, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		f, err := Lock(home, name)
		if !errors.Is(err, ErrBusy) {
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
func AcquireIndex(ctx context.Context, home string) (func(), error) {
	access, err := WaitLock(ctx, home, "access.lock")
	if err != nil {
		return nil, err
	}
	session, err := WaitLock(ctx, home, "session.lock")
	if err != nil {
		access.Close()
		return nil, err
	}
	return func() { session.Close(); access.Close() }, nil
}
