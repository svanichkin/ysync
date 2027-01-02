package tui

import (
	"fmt"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func (m *classic) archiveRequest(id, dir string, action engine.ArchiveAction) {
	m.busy = true
	done := m.done
	go func() {
		a, err := engine.ManageArchive(m.ctx, m.home, id, dir, action)
		done <- menuResult{args: []string{"archive"}, archive: a, err: err}
	}()
}

func (m *classic) showArchive(a *engine.Archive) {
	for len(m.stack) > 1 && m.top().current().key != "archive" {
		m.back()
	}
	list := new(column)
	action := func(label, confirm, op string, files []engine.SavedFile) entry {
		return entry{name: label, confirm: confirm, run: func() { m.archiveRequest(a.ID, a.Root, engine.ArchiveAction{Op: op, Files: files}) }}
	}
	for i := range a.Versions {
		v := a.Versions[i]
		detail := new(column)
		one := a.Versions[i : i+1]
		detail.items = append(detail.items, action(tr("Restore"), tr("RestoreAll"), "restore", one))
		del := deleteItem(func() { m.archiveRequest(a.ID, a.Root, engine.ArchiveAction{Op: "delete", Files: one}) })
		del.confirm = tr("DeleteOne")
		m.navigation(detail, false, del)
		list.add(v.Old.At.Local().Format("02.01.2006 15:04:05")+"  "+profile.Clean(v.Old.Path), detail, nil)
	}
	if len(a.Versions) > 0 {
		list.apart = len(list.items)
		list.items = append(list.items, action(tr("ClearHistory"), fmt.Sprintf(tr("DeleteAll"), len(a.Versions)), "delete", a.Versions))
	}
	if len(a.Parts) > 0 {
		list.items = append(list.items, action(fmt.Sprintf(tr("ResetDownloads"), len(a.Parts)), tr("DownloadAgain"), "parts", a.Parts))
	}
	if len(list.items) == 0 {
		list.add(tr("EmptyHistory"), nil, nil)
	}
	m.navigation(list, false)
	m.push(list)
}
