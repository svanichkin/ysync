package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/svanichkin/ysync/internal/engine"
)

func (e *entry) showConnection(d *engine.Diagnostics) {
	e.mark = "●"
	e.tone = [3]int{128, 128, 128}
	if e.key == "peers" {
		e.name = tr("UnknownPeers")
	}
	if d == nil {
		return
	}
	var on bool
	if e.key == "peers" {
		e.name = fmt.Sprintf(tr("Peers"), d.Peers)
		on = d.Peers > 0
	} else {
		_, on = slices.BinarySearch(d.Online, strings.TrimPrefix(e.key, "peer:"))
	}
	e.tone = [3]int{230, 40, 40}
	if on {
		e.tone = [3]int{40, 200, 70}
	}
}
