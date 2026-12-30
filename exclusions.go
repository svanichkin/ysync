package main

import (
	"io/fs"
	"os"
	"path/filepath"
)

func (m *classic) exclusionMenu(parent *column, name string, s share) {
	c := new(column)
	for _, p := range s.Exclude {
		detail := new(column)
		m.navigation(detail, false, entry{name: "−", tone: [3]int{230, 40, 40}, confirm: "✓", run: func() { m.execute([]string{"unexclude", name, p}) }})
		c.add(clean(p), detail, nil)
		c.items[len(c.items)-1].key = "exclude:" + p
	}
	m.navigation(c, false, entry{name: "+", key: "add-exclusion", tone: [3]int{40, 200, 70}, run: func() {
		m.pickExclusion(name, s, ".")
	}})
	parent.add(filepath.Base(s.Path), c, nil)
	parent.items[len(parent.items)-1].key = "share:" + name
}

func (m *classic) pickExclusion(name string, s share, dir string) {
	root, err := os.OpenRoot(s.Path)
	if err != nil {
		m.message(err.Error())
		return
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		m.message(err.Error())
		return
	}
	c := new(column)
	for _, f := range entries {
		p := filepath.ToSlash(filepath.Join(dir, f.Name()))
		if f.Type()&os.ModeSymlink != 0 || s.skip(p, f.IsDir()) {
			continue
		}
		if v, err := rulePath(p); err != nil || v != p {
			continue
		}
		if f.IsDir() {
			c.items = append(c.items, entry{name: clean(f.Name()), icon: ">", run: func() { m.pickExclusion(name, s, p) }})
		} else if f.Type().IsRegular() {
			m.command(c, clean(f.Name()), "exclude", name, p)
		}
	}
	var actions []entry
	if dir != "." && !s.skip(dir, false) {
		actions = append(actions, entry{name: "✓", tone: [3]int{40, 200, 70}, run: func() { m.execute([]string{"exclude", name, dir}) }})
	}
	m.navigation(c, false, actions...)
	m.push(c)
}
