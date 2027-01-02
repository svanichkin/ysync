package engine

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/svanichkin/ysync/internal/lang"

	"github.com/svanichkin/ysync/internal/profile"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

type SavedFile struct {
	Old  folder.Old
	rel  string
	info fs.FileInfo
}
type Archive struct {
	ID, Root        string
	Versions, Parts []SavedFile
}
type ArchiveAction struct {
	Op    string
	Files []SavedFile
}

var partialName = regexp.MustCompile("^[0-9a-f]{24}-[0-9a-f]{64}$")

func readArchive(f *folder.Folder, root *os.Root, id, dir string) (*Archive, error) {
	a := &Archive{ID: id, Root: dir}
	versions, err := f.Old()
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		rel := filepath.Base(v.File)
		st, err := os.Lstat(v.File)
		if err != nil {
			return nil, err
		}
		if st.Mode().IsRegular() {
			a.Versions = append(a.Versions, SavedFile{v, rel, st})
		}
	}
	slices.Reverse(a.Versions)
	items, err := fs.ReadDir(root.FS(), ".yggsync/tmp")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, item := range items {
		if !partialName.MatchString(item.Name()) {
			continue
		}
		st, err := item.Info()
		if err != nil {
			return nil, err
		}
		if st.Mode().IsRegular() {
			a.Parts = append(a.Parts, SavedFile{rel: filepath.Join(".yggsync", "tmp", item.Name()), info: st})
		}
	}
	return a, nil
}

// Use only the entries shown at confirmation. A later transfer or reused
// archive name must survive a stale menu.
func applyArchive(ctx context.Context, f *folder.Folder, root *os.Root, a *Archive, action ArchiveAction) error {
	current := a.Versions
	switch action.Op {
	case "restore":
		if len(action.Files) != 1 {
			return errors.New(lang.T("HistoryChanged"))
		}
	case "parts":
		current = a.Parts
	case "delete":
	default:
		return errors.New(lang.T("HistoryChanged"))
	}
	byName := map[string]SavedFile{}
	for _, v := range current {
		byName[v.rel] = v
	}
	for _, v := range action.Files {
		now, ok := byName[v.rel]
		if !ok || !os.SameFile(now.info, v.info) || now.info.Size() != v.info.Size() || !now.info.ModTime().Equal(v.info.ModTime()) {
			return errors.New(lang.T("HistoryChanged"))
		}
	}
	if action.Op == "restore" {
		return f.Restore(ctx, byName[action.Files[0].rel].Old)
	}
	for _, v := range action.Files {
		if action.Op == "delete" {
			if err := f.DiscardOld(byName[v.rel].Old, v.info); err != nil {
				return err
			}
			continue
		}
		if err := root.Remove(v.rel); err != nil {
			return err
		}
	}
	if action.Op == "parts" {
		_ = root.Remove(".yggsync/tmp")
	}
	return nil
}

// Yield the daemon before examining the index or discarding resumable data.
func ManageArchive(ctx context.Context, home, id, dir string, action ArchiveAction) (out *Archive, err error) {
	home, err = profile.Canonical(home)
	if err != nil {
		return nil, err
	}
	release, err := profile.AcquireIndex(ctx, home)
	if err != nil {
		return nil, err
	}
	defer release()
	cfg, err := profile.Load(home)
	if err != nil {
		return nil, err
	}
	s, ok := cfg.Shares[id]
	if !ok || s.Path != dir {
		return nil, errors.New(lang.T("HistoryChanged"))
	}
	key, err := profile.ReadKey(home)
	if err != nil {
		return nil, err
	}
	n, err := y.Open(y.Config{Key: key, Address: profile.Address(key), Dir: filepath.Join(home, "state"), Shared: cfg.Shared(), Exclude: cfg.Filters()})
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, n.Close()) }()
	opts, err := s.Options(5*time.Second, cfg.Rules, nil)
	if err != nil {
		return nil, err
	}
	f, err := folder.Share(n, id, dir, opts)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for _, sub := range []string{".yggsync", ".yggsync/tmp"} {
		st, e := r.Lstat(sub)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if !st.IsDir() {
			return nil, errors.New(lang.T("HistoryChanged"))
		}
	}
	a, err := readArchive(f, r, id, dir)
	if err != nil || action.Op == "" {
		return a, err
	}
	if err = applyArchive(ctx, f, r, a, action); err != nil {
		return nil, err
	}
	return readArchive(f, r, id, dir)
}
