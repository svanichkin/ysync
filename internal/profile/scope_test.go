package profile

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOfferWithLegacyPath(t *testing.T) {
	home := t.TempDir()
	base, err := Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(base, "Downloads")
	parent := filepath.Join(base, "Vault")
	for _, dir := range []string{old, parent} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	next := filepath.Join(parent, "9p2000")
	cfg := Config{Shares: map[string]Share{"f": {Path: old, Policy: "auto", Devices: []string{"other"}}}, Groups: GroupMap{"peer": {"g": {Title: "Тест", Offers: map[string]string{"f": "9p2000"}}}}}
	bind := func() error { return cfg.BindFolder(home, "peer", "g", "f", parent, "9p2000") }
	if cfg.FolderScope(home, "peer", "f", "9p2000").Access(parent) == Selectable || bind() == nil {
		t.Fatal("relocated an active root")
	}
	if _, err := os.Stat(next); !os.IsNotExist(err) {
		t.Fatal("unexpected directory", err)
	}
	s := cfg.Shares["f"]
	s.Devices = nil
	cfg.Shares["f"] = s
	if err := bind(); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Shares["f"]; got.Path != next || !slices.Equal(got.Devices, []string{"peer"}) {
		t.Fatal(got)
	}
}
