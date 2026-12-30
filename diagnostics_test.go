package main

import (
	"github.com/yggdrasil-network/yggdrasil-go/src/core"
	"testing"
	"time"
)

func TestDiagnosticPeers(t *testing.T) {
	if got := activePeers([]core.PeerInfo{{Up: true}, {Key: []byte{1}}, {Up: true, Key: []byte{2}}}); got != 1 {
		t.Fatal(got)
	}
	m := classic{home: t.TempDir()}
	if err := initHome(m.home); err != nil {
		t.Fatal(err)
	}
	m.init()
	m.focusChild("Настройки")
	if m.top().nav != 3 || m.top().items[2].rightIcon() != "" || m.top().items[2].label() != "● Пиры: —" {
		t.Fatal(m.top().items)
	}
}
func awaitPeerCount(t *testing.T, home, label string, tone [3]int) {
	t.Helper()
	e := entry{key: "peers"}
	deadline := time.Now().Add(6 * time.Second)
	for {
		e.showConnection(readDiagnostics(home, true))
		if e.label() == label && e.tone == tone {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("wanted %q, got %q %v", label, e.label(), e.tone)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
