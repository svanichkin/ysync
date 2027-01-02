package engine

import (
	"testing"

	"github.com/svanichkin/ysync/internal/profile"
)

func TestConcurrentGroupRenames(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, h := range []string{a, b} {
		if err := profile.InitHome(h); err != nil {
			t.Fatal(err)
		}
	}
	ka, _ := profile.ReadKey(a)
	kb, _ := profile.ReadKey(b)
	aa, bb := profile.Address(ka), profile.Address(kb)
	id := profile.NewSyncID()
	for _, p := range []struct{ home, peer, title string }{{a, bb, "Личные"}, {b, aa, "Семья"}} {
		if err := Execute(t.Context(), p.home, []string{"device", "add", p.peer}); err != nil {
			t.Fatal(err)
		}
		if err := profile.EditGroup(p.home, p.peer, id, "", p.title); err != nil {
			t.Fatal(err)
		}
	}
	ca, _ := profile.Load(a)
	cb, _ := profile.Load(b)
	for range 2 {
		if err := profile.MergeCatalog(t.Context(), a, aa, bb, cb.Catalog(aa)); err != nil {
			t.Fatal(err)
		}
		if err := profile.MergeCatalog(t.Context(), b, bb, aa, ca.Catalog(bb)); err != nil {
			t.Fatal(err)
		}
	}
	ca, _ = profile.Load(a)
	cb, _ = profile.Load(b)
	if ca.Groups[bb][id].Title == "" || ca.Groups[bb][id].Title != cb.Groups[aa][id].Title || ca.Groups[bb][id].Writer != max(aa, bb) {
		t.Fatal("rename divergence")
	}
	if err := Execute(t.Context(), a, []string{"device", "remove-group", bb, id}); err != nil {
		t.Fatal(err)
	}
	if err := profile.EditGroup(b, aa, id, cb.Groups[aa][id].Title, "Офлайн"); err != nil {
		t.Fatal(err)
	}
	ca, _ = profile.Load(a)
	cb, _ = profile.Load(b)
	for range 2 {
		if err := profile.MergeCatalog(t.Context(), a, aa, bb, cb.Catalog(aa)); err != nil {
			t.Fatal(err)
		}
		if err := profile.MergeCatalog(t.Context(), b, bb, aa, ca.Catalog(bb)); err != nil {
			t.Fatal(err)
		}
	}
	ca, _ = profile.Load(a)
	cb, _ = profile.Load(b)
	if !ca.Groups[bb][id].Deleted || !cb.Groups[aa][id].Deleted {
		t.Fatal("offline rename revived group")
	}
	if err := profile.EditGroup(a, bb, profile.NewSyncID(), "", "Семья"); err != nil {
		t.Fatal(err)
	}
}
