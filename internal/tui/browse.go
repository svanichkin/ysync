package tui

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/svanichkin/ysync/internal/profile"
)

func (m *classic) chooseFolderFor(scope profile.FolderScope, choose func(string)) {
	dir, err := os.UserHomeDir()
	if err != nil {
		m.message(err.Error())
		return
	}
	m.startBrowser(dir, scope, choose)
}

// Only the last ticked directory is submitted on exit from the chooser.
type folderBrowser struct {
	scope    profile.FolderScope
	m        *classic
	depth    int
	choose   func(string)
	selected string
	tick     *entry
	columns  map[string]*column
}

func (m *classic) startBrowser(dir string, scope profile.FolderScope, choose func(string)) {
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
	root, err := profile.Canonical(dir)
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
			target, err = profile.Canonical(sub)
			if err != nil {
				continue
			}
			st, err := os.Stat(sub)
			if err != nil || !st.IsDir() {
				continue
			}
		}
		item := entry{name: profile.Clean(f.Name()), dir: sub, icon: ">", access: b.scope.Access(target)}
		if item.access == profile.Unavailable {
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
	if e.access == profile.Unavailable {
		return nil
	}
	child, err := c.browser.list(e.dir)
	if err != nil || child.nav == 0 {
		return nil
	}
	return child
}

func (b *folderBrowser) enter(e *entry) {
	if e.access == profile.Unavailable {
		b.m.blink(e)
		return
	}
	next, err := b.list(e.dir)
	if err != nil {
		b.m.message(err.Error())
		return
	}
	if e.access == profile.Selectable {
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
	c.items = append(c.items, entry{name: tr("Path"), key: "path", field: &path, valid: required, run: func() {
		if !b.m.checkFields(c) {
			return
		}
		selected, err := inputPath(path)
		if err != nil {
			b.m.message(err.Error())
			return
		}
		if b.scope.Access(selected) != profile.Selectable {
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
