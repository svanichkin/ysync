package main

import (
	"cmp"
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
func (m *classic) browse(value *string) {
	dir, err := os.UserHomeDir()
	if *value != "" {
		dir, err = inputPath(*value)
	}
	if err != nil {
		m.message(err.Error())
		return
	}
	m.directory(dir, value, len(m.stack))
}
func (m *classic) directory(dir string, value *string, depth int) {
	files, err := os.ReadDir(dir)
	if err != nil {
		m.message(err.Error())
		return
	}
	c := new(column)
	closeBrowser := func() {
		for len(m.stack) > depth {
			m.back()
		}
	}
	c.add("✓ "+shortPath(dir), nil, func() { *value = dir; closeBrowser() })
	parent := filepath.Dir(dir)
	if parent != dir && len(m.stack) == depth {
		c.add("..", nil, func() { m.back(); m.directory(parent, value, depth) })
	}
	slices.SortStableFunc(files, func(a, b os.DirEntry) int { return cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name())) })
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".") {
			continue
		}
		sub := filepath.Join(dir, f.Name())
		if !f.IsDir() {
			if f.Type()&os.ModeSymlink == 0 {
				continue
			}
			st, err := os.Stat(sub)
			if err != nil || !st.IsDir() {
				continue
			}
		}
		c.add(clean(f.Name())+"  >", nil, func() { m.directory(sub, value, depth) })
	}
	m.navigation(c, false)
	c.items[c.nav+1].run = closeBrowser
	m.push(c)
}
