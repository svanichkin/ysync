package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestFolderChanges(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if err := engine.Execute(t.Context(), home, args); err != nil {
			t.Fatal(err)
		}
	}
	run("share", "docs", root)
	other := t.TempDir()
	run("share", "other", other)
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(other, "private"), "other")
	path := filepath.Join(root, "first note")
	write(path, "one")
	run("status")
	write(path, "changed body")
	run("status")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	run("status")
	write(path, "new")
	run("status")
	read := func(before *changePage) *changePage {
		p, err := readChanges(t.Context(), home, "docs", before)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := read(nil)
	if len(p.rows) != 4 {
		t.Fatalf("%+v", p.rows)
	}
	for i, style := range []activityStyle{addedStyle, deletedStyle, changedStyle, addedStyle} {
		if v := p.rows[i]; v.style != style || v.path != "first note" || v.author == "" {
			t.Fatal(i, v)
		}
	}
	for i := 0; i < changePageSize; i++ {
		write(filepath.Join(root, fmt.Sprint(i)), "x")
	}
	run("status")
	lock, err := profile.Lock(home, "session.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	p = read(nil)
	if len(p.rows) != changePageSize || !p.older {
		t.Fatal(len(p.rows), p.older)
	}
	prev := read(p)
	if prev.older || len(prev.rows) != 4 || prev.rows[0].path != "first note" {
		t.Fatal(prev)
	}
	// A page boundary inside a single second must survive log rotation.
	log := filepath.Join(home, "ysync.out")
	var batch strings.Builder
	for i := 0; i < 101; i++ {
		fmt.Fprintf(&batch, "2099/01/01 00:00:00 docs %q: INFO ready\n", fmt.Sprint(i))
	}
	write(log, batch.String()+"1999/01/01 00:00:00 docs \"old\": INFO ready\n")
	first := read(nil)
	if len(first.rows) != 100 || !first.older || first.rows[0].style != infoStyle || first.rows[99].path != `"1": INFO ready` {
		t.Fatal("incorrect first page")
	}
	write(log, "")
	second := read(first)
	if len(second.rows) != 100 || !second.older || second.rows[0].path != `"0": INFO ready` || second.rows[1].seq != p.rows[0].seq {
		t.Fatal("lost snapshot or file event")
	}
	third := read(second)
	if len(third.rows) != 6 || third.older || third.rows[5].path != `"old": INFO ready` {
		t.Fatal("incorrect last page")
	}
	journal := filepath.Join(home, "state", "journal.jsonl")
	appendLine := func(line string) {
		f, err := os.OpenFile(journal, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.WriteString(line); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	appendLine("unfinished")
	if got := read(nil); got.rows[0].seq != p.rows[0].seq {
		t.Fatal("unstable snapshot")
	}
	if data, err := os.ReadFile(journal); err != nil || !strings.HasSuffix(string(data), "unfinished") {
		t.Fatal("journal modified")
	}
	appendLine("\n")
	if _, err := readChanges(t.Context(), home, "docs", nil); err == nil {
		t.Fatal("corrupted record ignored")
	}
}
func TestLogStyles(t *testing.T) {
	home := t.TempDir()
	for ext, body := range map[string]string{
		"out": "2026/12/30 09:00:00 ready\n",
		"err": "2026/12/30 09:00:01 other \"note\": ignored\n2026/12/30 09:00:02 docs \"a b\": yggsync: the connection ended: EOF\n2026/12/30 09:00:03 docs \"warning: file\": disk full\n",
	} {
		if err := os.WriteFile(filepath.Join(home, "ysync."+ext), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	lines := readLogs(home, "docs")
	if len(lines) != 2 || lines[0].style != errorStyle || lines[1].style != warningStyle {
		t.Fatal(lines)
	}
	all := readLogs(home, "")
	if len(all) != 4 || all[3].style != infoStyle {
		t.Fatal(all)
	}
	m := classic{stack: []*column{{items: []entry{{name: "root"}}}}, cols: 96}
	m.showLogs(lines)
	if m.top().current().mark != "✕" || m.top().items[1].tone != warningStyle.tone {
		t.Fatal("missing icon or color")
	}
	m.open()
	if !strings.Contains(m.top().items[1].name, "disk full") {
		t.Fatal("missing log details")
	}
	marks := map[string]bool{}
	colors := map[[3]int]bool{}
	for _, s := range []activityStyle{infoStyle, warningStyle, errorStyle, addedStyle, deletedStyle, changedStyle, settledStyle, receivedStyle} {
		if marks[s.mark] || colors[s.tone] || tr(s.key) == "" {
			t.Fatal(s)
		}
		marks[s.mark] = true
		colors[s.tone] = true
	}
}
func TestHistoryMenu(t *testing.T) {
	m := classic{cols: 100}
	cfg := profile.Config{Shares: map[string]profile.Share{"docs": {Path: t.TempDir(), Devices: []string{"peer"}}}}
	c := m.groupFolders(cfg, "peer", profile.LegacyGroup, profile.SyncGroup{})
	m.stack = []*column{c}
	m.open()
	m.focusChild(tr("History"))
	if m.top().nav != 2 || m.top().current().key != "changes" || m.top().items[1].key != "archive" {
		t.Fatal("missing history views")
	}
	p := &changePage{rows: []fileChange{{path: "abc", at: time.Now(), author: "one", peer: "two", style: receivedStyle}}, names: map[string]string{"one": "Laptop", "two": "Desktop"}}
	m.showChanges(p)
	m.open()
	if !strings.Contains(m.top().items[2].name, "Laptop") || !strings.Contains(m.top().items[3].name, "Desktop") {
		t.Fatal("author and sender")
	}
}

func TestExplicitLogLevel(t *testing.T) {
	for _, c := range []struct {
		stream, message string
		want            activityStyle
	}{
		{"out", "[WARN] offline", warningStyle},
		{"err", "WARNING: offline", warningStyle},
		{"out", "ERROR: disk full", errorStyle},
		{"err", "INFO started", infoStyle},
	} {
		if got := logStyle(c.stream, c.message); got != c.want {
			t.Errorf("%s: got %v, want %v", c.message, got, c.want)
		}
	}
}
