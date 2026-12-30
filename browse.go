package main

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func shortPath(path string) string {
	if home, e := os.UserHomeDir(); e == nil && inside(home, path) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}
func (m *classic) chooseFolder() {
	dir, err := os.UserHomeDir()
	if err != nil {
		m.message(err.Error())
		return
	}
	m.startBrowser(dir, m.confirmFolder)
}

func suggestedID(dir string) string {
	base := filepath.Base(dir)
	if validName.MatchString(base) {
		return base
	}
	sum := sha256.Sum256([]byte(base))
	return fmt.Sprintf("folder-%x", sum[:6])
}

func (m *classic) confirmFolder(dir string) {
	id := suggestedID(dir)
	c := new(column)
	c.add(shortPath(dir), nil, func() {
		m.browseFrom(filepath.Dir(dir), dir, func(next string) {
			if id == suggestedID(dir) {
				id = suggestedID(next)
			}
			dir = next
			c.items[0].name = shortPath(next)
			c.pos = 0
		})
	})
	c.items[0].icon = ">"
	c.items = append(c.items, entry{name: "ID на устройствах", key: "shareID", field: &id})
	c.add("Синхронизировать", nil, func() {
		if !validName.MatchString(id) {
			m.message("ID · 1–64 символа, латиница, цифры, - или _")
			return
		}
		m.execute([]string{"share", id, dir})
	})
	c.pos = 2
	m.navigation(c, false)
	c.items[c.nav+1].run = m.back
	m.push(c)
}

// A chooser owns its columns for one visit, like Say's browseTo.
// Selection is a draft. Leaving the chooser never starts synchronization.
type folderBrowser struct {
	m        *classic
	depth    int
	choose   func(string)
	selected string
	tick     *entry
	columns  map[string]*column
}

func (m *classic) startBrowser(dir string, choose func(string)) {
	m.browseFrom(dir, "", choose)
}
func (m *classic) browseFrom(dir, selected string, choose func(string)) {
	b := &folderBrowser{m: m, depth: len(m.stack), choose: choose, selected: selected, columns: make(map[string]*column)}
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
		if len(chain) == 0 && selected != "" {
			i := slices.IndexFunc(c.items, func(e entry) bool { return e.dir == selected })
			if i >= 0 {
				c.pos = i
				b.selectEntry(&c.items[i])
			} else {
				b.selected = ""
			}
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
	c := &column{browser: b, path: dir}
	slices.SortStableFunc(files, func(a, b os.DirEntry) int { return cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name())) })
	for _, f := range files {
		sub := filepath.Join(dir, f.Name())
		if strings.HasPrefix(f.Name(), ".") && b.columns[sub] == nil && sub != b.selected {
			continue
		}
		if !f.IsDir() {
			if f.Type()&os.ModeSymlink == 0 {
				continue
			}
			st, err := os.Stat(sub)
			if err != nil || !st.IsDir() {
				continue
			}
		}
		c.items = append(c.items, entry{name: clean(f.Name()), dir: sub, icon: ">"})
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
	child, err := c.browser.list(e.dir)
	if err != nil || child.nav == 0 {
		return nil
	}
	return child
}

func (b *folderBrowser) enter(e *entry) {
	next, err := b.list(e.dir)
	if err != nil {
		b.m.message(err.Error())
		return
	}
	if b.tick == e && next.nav == 0 {
		b.finish()
		return
	}
	b.selectEntry(e)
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
	c.items = append(c.items, entry{name: "Путь", key: "path", field: &path, run: func() {
		selected, err := inputPath(path)
		if err != nil {
			b.m.message(err.Error())
			return
		}
		b.selected = selected
		b.finish()
	}})
	b.m.navigation(c, false)
	c.items[c.nav+1].run = b.close
	b.m.push(c)
}
