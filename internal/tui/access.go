package tui

import "github.com/rivo/uniseg"

// Like the QR frame in Say, the notice and active menu form one vertically
// centred group. Only the menu owns focus and mouse hit regions.
func (m *classic) accessLines(w, h int) []string {
	d := m.status.diag
	c := m.top()
	if !m.status.waiting || d == nil || d.DeniedFolder == "" || c.browser != nil || c.current().field != nil {
		return nil
	}
	if c != m.stack[0] && !hasDaemonItems(c) {
		return nil
	}
	// Leave the outer margins, two frames, a gap and the selected menu row.
	room := h - 10
	if room < 2 {
		return nil
	}
	title := wrap(tr("FolderPermission"), w-8)
	path := wrap(d.DeniedFolder, w-8)
	if len(title) >= room {
		return nil
	}
	if keep := room - len(title); len(path) > keep {
		path = path[len(path)-keep:]
		g := uniseg.NewGraphemes(path[0])
		if uniseg.StringWidth(path[0]) == w-8 && g.Next() {
			path[0] = path[0][len(g.Str()):]
		}
		path[0] = "…" + path[0]
	}
	return append(title, path...)
}

func hasDaemonItems(c *column) bool {
	for _, e := range c.items {
		if e.key == "daemon" || e.key == "daemon-logs" {
			return true
		}
	}
	return false
}

func drawAccess(cv *hudCanvas, lines []string, left, width, top int) {
	frameLinesOf(seed+0xacc, false, false).draw(cv, top, left-2, width+4, len(lines)+2, waitingTone)
	for i, line := range lines {
		color := normal
		if i == 0 {
			color = waitingTone
		}
		cv.text(left+(width-uniseg.StringWidth(line))/2, top+1+i, line, color, [3]int{})
	}
}
