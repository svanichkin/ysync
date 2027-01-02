package profile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/svanichkin/ysync/internal/lang"
)

type FolderAccess int

const (
	Selectable FolderAccess = iota
	TraverseOnly
	Unavailable
)

// A parent of an occupied root may be opened to reach a free sibling.
// Exact reuse is allowed only for the same binding or a new grant.
type FolderScope struct {
	profile, peer, id, child string
	shares                   map[string]Share
}

func (cfg Config) FolderScope(home, peer, id, child string) FolderScope {
	profile, err := Canonical(home)
	if err != nil {
		profile = home
	}
	shares := make(map[string]Share, len(cfg.Shares))
	for key, v := range cfg.Shares {
		if real, err := Canonical(v.Path); err == nil {
			v.Path = real
		}
		shares[key] = v
	}
	return FolderScope{profile, peer, id, child, shares}
}

// An incoming offer may reuse an active share, but must never relocate it
// for other peers. Explicit repath has a separate confirmation flow.
func (s FolderScope) pinned() bool {
	v := s.shares[s.id]
	return s.child != "" && len(v.Devices) > 0 && !slices.Contains(v.Devices, s.peer)
}
func (s FolderScope) Access(parent string) FolderAccess {
	if s.pinned() && !inside(parent, s.shares[s.id].Path) {
		return Unavailable
	}
	if s.child == "" {
		return s.rootAccess(parent)
	}
	if s.rootAccess(parent) == Unavailable || parent == s.shares[s.id].Path {
		return Unavailable
	}
	if _, err := s.destination(parent); err != nil {
		return TraverseOnly
	}
	return Selectable
}

// The peer supplies only a leaf name. Never follow an existing link at that leaf.
func (s FolderScope) destination(parent string) (string, error) {
	if !ValidTitle(s.child) || !filepath.IsLocal(s.child) || filepath.Base(s.child) != s.child || s.child == ".yggsync" {
		return "", errors.New(lang.T("InvalidFolder"))
	}
	dir := filepath.Join(parent, s.child)
	if s.pinned() && dir != s.shares[s.id].Path {
		return "", errors.New(lang.T("FolderInUse"))
	}
	if s.rootAccess(dir) != Selectable {
		return "", errors.New(lang.T("RootsOverlap"))
	}
	st, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New(lang.T("PathUsed"))
	}
	if dir != s.shares[s.id].Path {
		f, err := os.Open(dir)
		if err != nil {
			return "", err
		}
		defer f.Close()
		if _, err := f.Readdirnames(1); err != io.EOF {
			if err != nil {
				return "", err
			}
			return "", errors.New(lang.T("Nonempty"))
		}
	}
	return dir, nil
}

// Called under config.lock, after checking the current offer or binding.
func (s FolderScope) Prepare(parent string) (string, error) {
	dir, err := s.destination(parent)
	if err != nil {
		return "", err
	}
	if err = os.Mkdir(dir, 0700); errors.Is(err, os.ErrExist) {
		return s.destination(parent)
	}
	return dir, err
}

func (s FolderScope) rootAccess(path string) FolderAccess {
	if s.profile != "" {
		if inside(s.profile, path) {
			return Unavailable
		}
		if inside(path, s.profile) {
			return TraverseOnly
		}
	}
	for id, v := range s.shares {
		if path == v.Path && (id == s.id || s.id == "" && !slices.Contains(v.Devices, s.peer)) {
			return Selectable
		}
		if inside(v.Path, path) {
			return Unavailable
		}
		if inside(path, v.Path) {
			return TraverseOnly
		}
	}
	return Selectable
}
