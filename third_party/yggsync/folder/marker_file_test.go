package folder

import (
	"crypto/rand"
	"errors"
	"os"
	"testing"

	"github.com/svanichkin/yggsync"
)

func TestFileMarker(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	id := rand.Text()
	if err = writeFileMarker(r, id); err != nil {
		t.Fatal(err)
	}
	if err = writeFileMarker(r, rand.Text()); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrote marker: %v", err)
	}
	f := &Folder{id: id, dir: r.Name()}
	fi, err := r.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	f.checkedRoot.Store(&fi)
	if err = f.here(r); err != nil {
		t.Fatal(err)
	}
	if err = r.Remove(idFile); err != nil {
		t.Fatal(err)
	}
	if err = f.here(r); !errors.Is(err, yggsync.ErrAway) {
		t.Fatalf("missing fallback: %v", err)
	}
}
