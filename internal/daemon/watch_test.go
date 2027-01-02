package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/profile"
)

func TestWatchStopIsProfileScoped(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	lock, e := profile.Lock(home, "watch.lock")
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if on, e := watching(other); e != nil || on {
		t.Fatal(on, e)
	}
	if on, e := watching(home); e != nil || !on {
		t.Fatal(on, e)
	}
	if e = stopWatch(home); e == nil {
		t.Fatal("accepted stop without a generation")
	}
	if e = os.WriteFile(filepath.Join(home, "watch.ready"), []byte("generation"), 0600); e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() { result <- stopWatch(home) }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		b, _ := os.ReadFile(filepath.Join(home, "watch.stop"))
		if string(b) == "generation" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("missing stop token")
		}
		time.Sleep(time.Millisecond * 10)
	}
	if e = lock.Close(); e != nil {
		t.Fatal(e)
	}
	if e = <-result; e != nil {
		t.Fatal(e)
	}
}
