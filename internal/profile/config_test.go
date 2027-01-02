package profile

import (
	"testing"

	"github.com/svanichkin/yggsync/folder"
)

func TestSelection(t *testing.T) {
	s := Share{Include: []string{"media/photos"}, Exclude: []string{"media/photos/private"}}
	for _, tc := range []struct {
		k         string
		dir, skip bool
	}{
		{"media", true, false}, {"media", false, true}, {"media/photos/x", false, false}, {"media/photos2", true, true}, {"media/photos/private/p", false, true}, {"documents", true, true},
	} {
		if s.Skip(tc.k, tc.dir) != tc.skip {
			t.Error(tc.k)
		}
	}
	c := Config{Shares: map[string]Share{"v": s}}
	if err := c.Edit("exclude", []string{"v", "media/photos"}); err != nil {
		t.Fatal(err)
	}
	if !c.Shares["v"].Skip("documents", true) {
		t.Fatal("last exclusion exposed unrelated data")
	}
	for _, bad := range []string{"", ".", "../a", "/root", "a/../b", "a/*", ".yggsync/id"} {
		if _, e := rulePath(bad); e == nil {
			t.Error(bad)
		}
	}
	if (Share{Policy: "auto"}).Rule("p.JPG") != folder.KeepBoth || (Share{Policy: "auto"}).Rule("a.md") != folder.Ask {
		t.Fatal("wrong conflict policy")
	}
}
