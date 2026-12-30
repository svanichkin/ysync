package main

import (
	"cmp"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type folderAccess int

const (
	selectable folderAccess = iota
	traverseOnly
	unavailable
)

// A parent of an occupied root may be opened to reach a free sibling.
// Exact reuse is allowed only for the same binding or a new grant.
type folderScope struct {
	profile, peer, id, child string
	shares                   map[string]share
}

func (cfg config) folderScope(home, peer, id, child string) folderScope {
	profile, err := canonical(home)
	if err != nil {
		profile = home
	}
	shares := make(map[string]share, len(cfg.Shares))
	for key, v := range cfg.Shares {
		if real, err := canonical(v.Path); err == nil {
			v.Path = real
		}
		shares[key] = v
	}
	return folderScope{profile, peer, id, child, shares}
}

// An incoming offer may reuse an active share, but must never relocate it
// for other peers. Explicit repath has a separate confirmation flow.
func (s folderScope) pinned() bool {
	v := s.shares[s.id]
	return s.child != "" && len(v.Devices) > 0 && !slices.Contains(v.Devices, s.peer)
}
func (s folderScope) access(parent string) folderAccess {
	if s.pinned() && !inside(parent, s.shares[s.id].Path) {
		return unavailable
	}
	if s.child == "" {
		return s.rootAccess(parent)
	}
	if s.rootAccess(parent) == unavailable || parent == s.shares[s.id].Path {
		return unavailable
	}
	if _, err := s.destination(parent); err != nil {
		return traverseOnly
	}
	return selectable
}

// The peer supplies only a leaf name. Never follow an existing link at that leaf.
func (s folderScope) destination(parent string) (string, error) {
	if !validTitle(s.child) || !filepath.IsLocal(s.child) || filepath.Base(s.child) != s.child || s.child == ".yggsync" {
		return "", errors.New("Недопустимое имя папки")
	}
	dir := filepath.Join(parent, s.child)
	if s.pinned() && dir != s.shares[s.id].Path {
		return "", errors.New("Папка используется другими устройствами")
	}
	if s.rootAccess(dir) != selectable {
		return "", errors.New("Папки синхронизации пересекаются")
	}
	st, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New("Путь уже занят")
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
			return "", errors.New("Одноимённая папка не пуста")
		}
	}
	return dir, nil
}

// Called under config.lock, after checking the current offer or binding.
func (s folderScope) prepare(parent string) (string, error) {
	dir, err := s.destination(parent)
	if err != nil {
		return "", err
	}
	if err = os.Mkdir(dir, 0700); errors.Is(err, os.ErrExist) {
		return s.destination(parent)
	}
	return dir, err
}

func (s folderScope) rootAccess(path string) folderAccess {
	if s.profile != "" {
		if inside(s.profile, path) {
			return unavailable
		}
		if inside(path, s.profile) {
			return traverseOnly
		}
	}
	for id, v := range s.shares {
		if path == v.Path && (id == s.id || s.id == "" && !slices.Contains(v.Devices, s.peer)) {
			return selectable
		}
		if inside(v.Path, path) {
			return unavailable
		}
		if inside(path, v.Path) {
			return traverseOnly
		}
	}
	return selectable
}

func (m *classic) chooseFolderFor(scope folderScope, choose func(string)) {
	dir, err := os.UserHomeDir()
	if err != nil {
		m.message(err.Error())
		return
	}
	m.startBrowser(dir, scope, choose)
}

// Only the last ticked directory is submitted on exit from the chooser.
type folderBrowser struct {
	scope    folderScope
	m        *classic
	depth    int
	choose   func(string)
	selected string
	tick     *entry
	columns  map[string]*column
}

func (m *classic) startBrowser(dir string, scope folderScope, choose func(string)) {
	b := &folderBrowser{m: m, scope: scope, depth: len(m.stack), choose: choose, columns: make(map[string]*column)}
	// Build the path up to the filesystem root so Left works immediately.
	var chain []*column
	for {
		c, err := b.list(dir)
		if err != nil {
			if len(chain) == 0 {
				m.message(err.Error())
				return
			}
			break
		}
		if len(chain) > 0 {
			child := chain[len(chain)-1]
			i := slices.IndexFunc(c.items, func(e entry) bool { return e.dir == child.path })
			if i < 0 {
				break
			}
			c.pos = i
		}
		chain = append(chain, c)
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	slices.Reverse(chain)
	old := m.top()
	m.stack = append(m.stack, chain...)
	m.slide(old, 1)
}

func (b *folderBrowser) close() {
	old := b.m.top()
	clear(b.m.stack[b.depth:])
	b.m.stack = b.m.stack[:b.depth]
	b.m.slide(old, -1)
}
func (b *folderBrowser) finish() {
	b.close()
	if b.selected != "" {
		b.choose(b.selected)
	}
}

func (b *folderBrowser) list(dir string) (*column, error) {
	if c := b.columns[dir]; c != nil {
		return c, nil
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	root, err := canonical(dir)
	if err != nil {
		return nil, err
	}
	c := &column{browser: b, path: dir}
	slices.SortStableFunc(files, func(a, b os.DirEntry) int { return cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name())) })
	for _, f := range files {
		sub := filepath.Join(dir, f.Name())
		if strings.HasPrefix(f.Name(), ".") && b.columns[sub] == nil {
			continue
		}
		target := filepath.Join(root, f.Name())
		if !f.IsDir() {
			if f.Type()&os.ModeSymlink == 0 {
				continue
			}
			target, err = canonical(sub)
			if err != nil {
				continue
			}
			st, err := os.Stat(sub)
			if err != nil || !st.IsDir() {
				continue
			}
		}
		item := entry{name: clean(f.Name()), dir: sub, icon: ">", access: b.scope.access(target)}
		if item.access == unavailable {
			item.icon = ""
		}
		c.items = append(c.items, item)
	}
	b.m.navigation(c, false)
	c.items[c.nav+1].run = b.finish
	b.columns[dir] = c
	return c, nil
}

func (c *column) preview() *column {
	e := c.current()
	if e.dir == "" {
		return e.child
	}
	if e.access == unavailable {
		return nil
	}
	child, err := c.browser.list(e.dir)
	if err != nil || child.nav == 0 {
		return nil
	}
	return child
}

func (b *folderBrowser) enter(e *entry) {
	if e.access == unavailable {
		b.m.blink(e)
		return
	}
	next, err := b.list(e.dir)
	if err != nil {
		b.m.message(err.Error())
		return
	}
	if e.access == selectable {
		b.selectEntry(e)
	} else if next.nav == 0 {
		b.m.blink(e)
	}
	if next.nav > 0 {
		b.m.push(next)
	}
}

func (b *folderBrowser) selectEntry(e *entry) {
	if b.tick != nil {
		b.tick.mark = ""
		b.tick.tone = [3]int{}
	}
	b.tick = e
	b.selected = e.dir
	e.indicator(true, nil)
}

func (b *folderBrowser) input() {
	c := new(column)
	var path string
	c.items = append(c.items, entry{name: "Путь", key: "path", field: &path, valid: required, run: func() {
		if !b.m.checkFields(c) {
			return
		}
		selected, err := inputPath(path)
		if err != nil {
			b.m.message(err.Error())
			return
		}
		if b.scope.access(selected) != selectable {
			b.m.blink(&c.items[0])
			return
		}
		b.selected = selected
		b.finish()
	}})
	b.m.navigation(c, false)
	c.items[c.nav+1].run = func() {
		if b.m.tryBack() {
			b.close()
		}
	}
	b.m.push(c)
}
