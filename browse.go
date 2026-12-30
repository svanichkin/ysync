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
	m.directory(dir, m.confirmFolder, len(m.stack))
}

func (m *classic) confirmFolder(dir string) {
	base := filepath.Base(dir)
	id := base
	if !validName.MatchString(id) {
		sum := sha256.Sum256([]byte(base))
		id = fmt.Sprintf("folder-%x", sum[:6])
	}
	c := new(column)
	c.add(shortPath(dir), nil, func() { m.message(dir) })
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
func (m *classic) directory(dir string, choose func(string), depth int) {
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
	c.add("✓ "+shortPath(dir), nil, func() { closeBrowser(); choose(dir) })
	var path string
	c.items = append(c.items, entry{name: "Вставить путь", key: "path", field: &path, run: func() {
		if path == "" {
			return
		}
		selected, err := inputPath(path)
		if err != nil {
			m.message(err.Error())
			return
		}
		closeBrowser()
		choose(selected)
	}})
	parent := filepath.Dir(dir)
	if parent != dir && len(m.stack) == depth {
		c.add("..", nil, func() { m.back(); m.directory(parent, choose, depth) })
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
		c.add(clean(f.Name())+"  >", nil, func() { m.directory(sub, choose, depth) })
	}
	m.navigation(c, false)
	c.items[c.nav+1].run = closeBrowser
	m.push(c)
}
