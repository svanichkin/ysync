package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

func (m *classic) exclusionMenu(parent *column, name string, s share, peer string) {
	c := new(column)
	paths := s.PeerExclude[peer]
	pick := func(old string) {
		view := s
		view.Exclude = slices.Clone(s.Exclude)
		for _, v := range paths {
			if v != old {
				view.Exclude = append(view.Exclude, v)
			}
		}
		m.pickExclusion(view, ".", func(next string) {
			if old == "" {
				m.execute([]string{"device", "exclude", peer, name, next, s.Path})
				return
			}
			m.execute([]string{"device", "replace-exclusion", peer, name, next, s.Path, old})
		})
	}
	for _, p := range paths {
		detail := new(column)
		detail.items = append(detail.items, entry{name: clean(filepath.Join(s.Path, filepath.FromSlash(p))), icon: ">", run: func() { pick(p) }})
		remove := deleteItem(func() { m.execute([]string{"device", "unexclude", peer, name, p, s.Path}) })
		remove.confirm = "Снять исключение?"
		m.navigation(detail, false, remove)
		c.add(clean(p), detail, nil)
		c.items[len(c.items)-1].key = "exclude:" + p
	}
	m.navigation(c, false, entry{name: "+", key: "add-exclusion", tone: [3]int{40, 200, 70}, run: func() { pick("") }})
	parent.add("Исключить", c, nil)
}

func (m *classic) pickExclusion(s share, dir string, change func(string)) {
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
			c.items = append(c.items, entry{name: clean(f.Name()), icon: ">", run: func() { m.pickExclusion(s, p, change) }})
		} else if f.Type().IsRegular() {
			c.add(clean(f.Name()), nil, func() { change(p) })
		}
	}
	var actions []entry
	if dir != "." && !s.skip(dir, false) {
		actions = append(actions, entry{name: "✓", tone: [3]int{40, 200, 70}, run: func() { change(dir) }})
	}
	m.navigation(c, false, actions...)
	m.push(c)
}
