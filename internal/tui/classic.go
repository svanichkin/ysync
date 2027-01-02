// Terminal layout adapted from Say c6784e7 ui/home.go (AGPL-3.0, see internal/hud/LICENSE).
package tui

import (
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
	"github.com/svanichkin/ysync/internal/profile"
)

type hit struct{ row, left, right, level, index int }
type hudCanvas struct {
	s     tcell.Screen
	w, h  int
	inner bool
}

func rgb(c [3]int) tcell.Color { return tcell.NewRGBColor(int32(c[0]), int32(c[1]), int32(c[2])) }

var orange = [3]int{255, 140, 0}
var faint = [3]int{70, 70, 76}
var normal = [3]int{215, 215, 215}
var accent = [3]int{0, 255, 64}
var seed = rand.Uint64()

func (h *hudCanvas) set(y, x int, r rune, c [3]int) {
	if x < 0 || y < 0 || x >= h.w || y >= h.h {
		return
	}
	if h.inner && (x < 1 || x >= h.w-1 || y < 2 || y >= h.h-2) {
		return
	}
	h.s.SetContent(x, y, r, nil, tcell.StyleDefault.Foreground(rgb(c)).Background(rgb([3]int{})))
}
func wrap(s string, w int) []string {
	g := uniseg.NewGraphemes(profile.Clean(s))
	out := []string{}
	var line strings.Builder
	n := 0
	for g.Next() {
		if n > 0 && n+g.Width() > w {
			out = append(out, line.String())
			line.Reset()
			n = 0
		}
		n += g.Width()
		line.WriteString(g.Str())
	}
	return append(out, line.String())
}
func (h *hudCanvas) text(x, y int, s string, fg, bg [3]int) {
	style := tcell.StyleDefault.Foreground(rgb(fg)).Background(rgb(bg))
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		if x >= h.w-1 {
			break
		}
		if x > 0 && x+g.Width() <= h.w-1 && g.Width() > 0 {
			r := g.Runes()
			h.s.SetContent(x, y, r[0], r[1:], style)
		}
		x += g.Width()
	}
}
func (e entry) label() string {
	if e.mark != "" {
		return e.mark + " " + e.name
	}
	if e.field != nil {
		if *e.field == "" {
			return e.name
		}
		return *e.field
	}
	return e.name
}
func (e entry) rightIcon() string {
	if e.child != nil && e.name != "+" {
		return ">"
	}
	return e.icon
}
func (c *column) width(cols int) int {
	w := max(3, c.minWidth)
	for _, e := range c.items {
		n := uniseg.StringWidth(e.label())
		if e.rightIcon() != "" {
			n += 2
		}
		if e.field != nil {
			n += 1
		}
		w = max(w, n)
	}
	return min(w|1, max(3, cols-8))
}
func (m *classic) mouse(v *tcell.EventMouse) {
	switch v.Buttons() {
	case tcell.WheelUp:
		m.move(-1)
	case tcell.WheelDown:
		m.move(1)
	case tcell.Button1:
		x, y := v.Position()
		for _, a := range m.hits {
			if y != a.row || x < a.left || x > a.right {
				continue
			}
			level := len(m.stack) - 1
			if a.level > level {
				m.open()
			} else {
				for a.level < len(m.stack)-1 {
					if !m.tryBack() {
						return
					}
				}
			}
			if m.top().pos != a.index {
				m.top().leaveField()
				m.armed = nil
			}
			m.top().pos = a.index
			if a.level == level && m.top().current().field == nil {
				m.open()
			}
			return
		}
	}
}

const serviceFrame = 100 * time.Millisecond

// Substitute a single cell on the drawn copy, preserving width and selection.
func (m *classic) serviceFeedback(e entry, now time.Time) entry {
	if m.serviceKey == "" || e.key != m.serviceKey {
		return e
	}
	var symbol string
	switch {
	case m.serviceDone != nil:
		frames := [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		symbol = frames[now.UnixNano()/int64(serviceFrame)%int64(len(frames))]
		if e.key == "autostart" {
			e.tone = waitingTone
		}
	case now.Before(m.serviceFailedUntil):
		symbol = "!"
		if e.key == "autostart" {
			e.tone = [3]int{230, 40, 40}
		}
	default:
		return e
	}
	if e.key == "autostart" {
		e.mark = symbol
	} else {
		e.icon = symbol
	}
	return e
}

func (m *classic) draw(s tcell.Screen) {
	frameTime := time.Now()
	elapsedBlink := time.Since(m.blinkAt)
	if elapsedBlink >= blinkTime {
		m.blinking = nil
	}
	hide := m.blinking != nil && (elapsedBlink/blinkEvery)%2 == 0
	w, h := s.Size()
	m.cols = w
	cv := hudCanvas{s, w, h, false}
	s.Fill(' ', tcell.StyleDefault.Background(rgb([3]int{})))
	s.HideCursor()
	defer s.Show()
	m.hits = m.hits[:0]
	if w < 12 || h < 7 {
		m.shift = 0
		return
	}
	borderLines(seed).draw(&cv, 0, 0, w, h, orange)
	cv.inner = true
	mid := (h - 1) / 2
	level := len(m.stack) - 1
	elapsed := float64(time.Since(m.at)) / float64(180*time.Millisecond)
	if elapsed >= 1 {
		m.shift = 0
	}
	offset := int(math.Round(float64(m.shift) * math.Pow(1-elapsed, 3)))
	cur := m.top()
	cw := cur.width(w)
	if m.armed != nil && m.armed == &cur.items[cur.pos] {
		cw = max(cw, min(uniseg.StringWidth(m.armed.confirm)|1, w-8))
	}
	lines := m.accessLines(w, h)
	noticeTop, menuTop := 0, 2
	if len(lines) > 0 {
		for _, line := range lines {
			cw = max(cw, uniseg.StringWidth(line))
		}
		groupHeight := len(lines) + 3 + cur.slot(len(cur.items)) + 2
		noticeTop = max(2, (h-groupHeight)/2)
		menuTop = noticeTop + len(lines) + 3
		mid = min(h-3, menuTop+1+cur.slot(cur.pos))
	}
	draw := func(c *column, l, i int) {
		width := c.width(w)
		if c == cur {
			width = cw
		}
		color := faint
		if i == level {
			color = accent
		}
		top := mid - c.slot(c.pos)
		frame := frameLinesOf(seed+uint64(i)+1, false, false)
		height := c.slot(len(c.items))
		frame.draw(&cv, top-1, l-2, width+4, height+2, color)
		drawDivider := func(row int, line string) {
			divider := top + row
			if divider >= 2 && divider < h-2 {
				at := (float64(row) + 0.5) / float64(height)
				cv.set(divider, l-2, leftTs[frame.weight(3, at)], color)
				cv.text(l-1, divider, line, color, [3]int{})
				cv.set(divider, l+width+1, rightTs[frame.weight(1, at)], color)
			}
		}
		// Terminal separators from Say ui/home.go, homeLayout.homeLines.
		lineWidth := width + 2
		if c.apart > 0 {
			drawDivider(c.apart, strings.Repeat("- ", (lineWidth+1)/2)[:lineWidth])
		}
		if c.nav > 0 {
			drawDivider(c.slot(c.nav)-1, strings.Repeat("─", lineWidth))
		}
		for j, e := range c.items {
			e = m.serviceFeedback(e, frameTime)
			y := top + c.slot(j)
			if y < 2 || y >= h-2 || c == cur && y < menuTop {
				continue
			}
			m.hits = append(m.hits, hit{y, l - 1, l + width, i, j})
			fg, bg := faint, [3]int{}
			if i == level && e.access != profile.Unavailable {
				fg = normal
			}
			if e.field != nil && *e.field == "" && i == level {
				fg = [3]int{128, 128, 128}
			}
			if j == c.pos {
				bg = color
				if e.access == profile.Unavailable {
					bg = faint
				}
				if i == level && e.tone != [3]int{} {
					bg = e.tone
				}
				// Say homeChosen uses the selected background's luminance.
				fg = [3]int{255, 255, 255}
				if 299*bg[0]+587*bg[1]+114*bg[2] > 135000 {
					fg = [3]int{}
				}
				cv.text(l-1, y, strings.Repeat(" ", width+2), fg, bg)
			}
			if hide && i == level && m.blinking == &c.items[j] {
				continue
			}
			label := e.label()
			if m.copied == &c.items[j] {
				label = tr("Copied")
			}
			if m.armed == &c.items[j] {
				label = e.confirm
			}
			editing := j == c.pos && i == level && e.field != nil
			if editing {
				if *e.field == "" {
					label = "▏" + e.name
				} else {
					label = *e.field + "▏"
				}
			}
			available := width
			icon := e.rightIcon()
			if icon != "" {
				available -= 2
			}
			if uniseg.StringWidth(label) > available {
				if editing {
					g := uniseg.NewGraphemes(label)
					n := uniseg.StringWidth(label)
					for n > width && g.Next() {
						n -= g.Width()
						label = label[len(g.Str()):]
					}
				} else {
					label = wrap(label, available)[0]
				}
			}
			x := l + width/2 - uniseg.StringWidth(label)/2
			if icon != "" {
				x = l
				cv.text(l+width-1, y, icon, fg, bg)
			}
			cv.text(x, y, label, fg, bg)
			if e.tone != [3]int{} {
				mark := e.mark
				if mark == "" {
					mark = e.name
				}
				if j != c.pos && i == level {
					cv.text(x, y, mark, e.tone, bg)
				}
			}
		}
	}
	left := (w-1)/2 - cw/2 + offset
	draw(cur, left, level)
	if len(lines) > 0 {
		// On short terminals a scrolled menu can extend behind the notice.
		if mid-cur.slot(cur.pos)-1 < menuTop {
			for y := noticeTop; y < menuTop; y++ {
				cv.text(left-2, y, strings.Repeat(" ", cw+4), [3]int{}, [3]int{})
			}
		}
		drawAccess(&cv, lines, left, cw, noticeTop)
	}
	if child := cur.preview(); child != nil {
		draw(child, left+cw+7, level+1)
		cv.text(left+cw+3, mid, "→", normal, [3]int{})
	}
	for i := level - 1; i >= 0 && left > 1; i-- {
		cv.text(left-4, mid, "→", normal, [3]int{})
		left -= m.stack[i].width(w) + 7
		draw(m.stack[i], left, i)
	}
}
