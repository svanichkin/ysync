package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

type savedFile struct {
	old  folder.Old
	rel  string
	info fs.FileInfo
}
type archive struct {
	id, root        string
	versions, parts []savedFile
}
type archiveAction struct {
	op    string
	files []savedFile
}

var partialName = regexp.MustCompile("^[0-9a-f]{24}-[0-9a-f]{64}$")
var changedHistory = errors.New("История изменилась. Откройте её заново")

func readArchive(f *folder.Folder, root *os.Root, id, dir string) (*archive, error) {
	a := &archive{id: id, root: dir}
	versions, err := f.Old()
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		rel, err := filepath.Rel(dir, v.File)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(filepath.ToSlash(rel), ".yggsync/old/") || !filepath.IsLocal(filepath.FromSlash(v.Path)) || strings.HasPrefix(strings.ToLower(v.Path), ".yggsync/") {
			continue
		}
		st, err := root.Lstat(rel)
		if err != nil {
			return nil, err
		}
		if st.Mode().IsRegular() {
			a.versions = append(a.versions, savedFile{v, rel, st})
		}
	}
	slices.Reverse(a.versions)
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
			a.parts = append(a.parts, savedFile{rel: filepath.Join(".yggsync", "tmp", item.Name()), info: st})
		}
	}
	return a, nil
}

// Use only the entries shown at confirmation. A later transfer or reused
// archive name must survive a stale menu.
func applyArchive(ctx context.Context, f *folder.Folder, root *os.Root, a *archive, action archiveAction) error {
	current := a.versions
	switch action.op {
	case "restore":
		if len(action.files) != 1 {
			return changedHistory
		}
	case "parts":
		current = a.parts
	case "delete":
	default:
		return changedHistory
	}
	byName := map[string]savedFile{}
	for _, v := range current {
		byName[v.rel] = v
	}
	for _, v := range action.files {
		now, ok := byName[v.rel]
		if !ok || !os.SameFile(now.info, v.info) || now.info.Size() != v.info.Size() || !now.info.ModTime().Equal(v.info.ModTime()) {
			return changedHistory
		}
	}
	if action.op == "restore" {
		return f.Restore(ctx, byName[action.files[0].rel].old)
	}
	for _, v := range action.files {
		if err := root.Remove(v.rel); err != nil {
			return err
		}
	}
	return nil
}

// Yield the daemon before examining the index or discarding resumable data.
func manageArchive(ctx context.Context, home, id, dir string, action archiveAction) (out *archive, err error) {
	home, err = canonical(home)
	if err != nil {
		return nil, err
	}
	release, err := acquireIndex(ctx, home)
	if err != nil {
		return nil, err
	}
	defer release()
	cfg, err := load(home)
	if err != nil {
		return nil, err
	}
	s, ok := cfg.Shares[id]
	if !ok || s.Path != dir {
		return nil, changedHistory
	}
	key, err := readKey(home)
	if err != nil {
		return nil, err
	}
	n, err := y.Open(y.Config{Key: key, Address: address(key), Dir: filepath.Join(home, "state"), Shared: cfg.shared(), Exclude: cfg.filters()})
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, n.Close()) }()
	opts, err := s.options(5*time.Second, cfg.Rules, nil)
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
	for _, sub := range []string{".yggsync", ".yggsync/old", ".yggsync/tmp"} {
		st, e := r.Lstat(sub)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if !st.IsDir() {
			return nil, changedHistory
		}
	}
	a, err := readArchive(f, r, id, dir)
	if err != nil || action.op == "" {
		return a, err
	}
	if err = applyArchive(ctx, f, r, a, action); err != nil {
		return nil, err
	}
	return readArchive(f, r, id, dir)
}

func (m *classic) archiveRequest(id, dir string, action archiveAction) {
	m.busy = true
	done := m.done
	go func() {
		a, err := manageArchive(m.ctx, m.home, id, dir, action)
		done <- menuResult{args: []string{"archive"}, archive: a, err: err}
	}()
}

func (m *classic) showArchive(a *archive) {
	for len(m.stack) > 1 && m.top().current().key != "archive" {
		m.back()
	}
	list := new(column)
	action := func(label, confirm, op string, files []savedFile) entry {
		return entry{name: label, confirm: confirm, run: func() { m.archiveRequest(a.id, a.root, archiveAction{op, files}) }}
	}
	for i := range a.versions {
		v := a.versions[i]
		detail := new(column)
		one := a.versions[i : i+1]
		detail.items = append(detail.items, action("Восстановить", "Вернуть на все устройства?", "restore", one))
		del := deleteItem(func() { m.archiveRequest(a.id, a.root, archiveAction{"delete", one}) })
		del.confirm = "Удалить эту копию навсегда?"
		m.navigation(detail, false, del)
		list.add(v.old.At.Local().Format("02.01.2006 15:04:05")+"  "+clean(v.old.Path), detail, nil)
	}
	if len(a.versions) > 0 {
		list.apart = len(list.items)
		list.items = append(list.items, action("Очистить историю", fmt.Sprintf("Удалить все копии (%d) навсегда?", len(a.versions)), "delete", a.versions))
	}
	if len(a.parts) > 0 {
		list.items = append(list.items, action(fmt.Sprintf("Сбросить загрузки (%d)", len(a.parts)), "Скачать заново?", "parts", a.parts))
	}
	if len(list.items) == 0 {
		list.add("История пуста", nil, nil)
	}
	m.navigation(list, false)
	m.push(list)
}
