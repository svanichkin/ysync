// Terminal layout adapted from Say c6784e7 ui/home.go (AGPL-3.0, see internal/hud/LICENSE).
package main

import (
	"math"
	"math/rand/v2"
	"strings"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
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
	h.s.SetContent(x, y, r, nil, tcell.StyleDefault.Foreground(rgb(c)).Background(tcell.ColorBlack))
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func wrap(s string, w int) []string {
	g := uniseg.NewGraphemes(clean(s))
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
	if e.field != nil {
		return e.name + "  " + *e.field
	}
	return e.name
}
func (c *column) width(cols int) int {
	w := 3
	for _, e := range c.items {
		n := uniseg.StringWidth(e.label())
		if e.child != nil {
			n += 2
		}
		if e.field != nil {
			n += 1
		}
		w = max(w, n)
	}
	return min(w, max(3, cols-8))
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
					m.back()
				}
			}
			m.top().pos = a.index
			if a.level == level && m.top().current().field == nil {
				m.open()
			}
			return
		}
	}
}
func (m *classic) draw(s tcell.Screen, status string) {
	w, h := s.Size()
	m.cols = w
	cv := hudCanvas{s, w, h, false}
	s.Fill(' ', tcell.StyleDefault.Background(tcell.ColorBlack))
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
	draw := func(c *column, l, i int) {
		width := c.width(w)
		color := faint
		if i == level {
			color = accent
		}
		top := mid - c.pos
		frameLinesOf(seed+uint64(i)+1, false, false).draw(&cv, top-1, l-2, width+4, len(c.items)+2, color)
		for j, e := range c.items {
			y := top + j
			if y < 2 || y >= h-2 {
				continue
			}
			m.hits = append(m.hits, hit{y, l - 1, l + width, i, j})
			fg, bg := faint, [3]int{}
			if i == level {
				fg = normal
			}
			if j == c.pos {
				bg = color
				fg = normal
				if i == level {
					fg = [3]int{}
				}
				cv.text(l-1, y, strings.Repeat(" ", width+2), fg, bg)
			}
			label := e.label()
			editing := j == c.pos && i == level && e.field != nil
			if editing {
				label += "▏"
			}
			if uniseg.StringWidth(label) > width {
				if editing {
					g := uniseg.NewGraphemes(label)
					n := uniseg.StringWidth(label)
					for n > width && g.Next() {
						n -= g.Width()
						label = label[len(g.Str()):]
					}
				} else {
					label = wrap(label, width)[0]
				}
			}
			x := l + width/2 - uniseg.StringWidth(label)/2
			if e.child != nil {
				x = l
				cv.text(l+width-1, y, ">", fg, bg)
			}
			cv.text(x, y, label, fg, bg)
		}
	}
	cur := m.top()
	cw := cur.width(w)
	left := (w-1)/2 - cw/2 + offset
	draw(cur, left, level)
	if child := cur.current().child; child != nil {
		draw(child, left+cw+7, level+1)
		cv.text(left+cw+3, mid, "→", normal, [3]int{})
	}
	for i := level - 1; i >= 0 && left > 1; i-- {
		cv.text(left-4, mid, "→", normal, [3]int{})
		left -= m.stack[i].width(w) + 7
		draw(m.stack[i], left, i)
	}
	hint := "↑ ↓   выбор    → Enter   открыть    ← Esc   назад    Q   выход"
	for _, a := range actions {
		if a.title == cur.current().name && cur.current().child == nil {
			hint = a.hint
		}
		if level > 0 && a.title == m.stack[level-1].current().name && cur.current().field != nil {
			hint = a.hint
		}
	}
	if m.busy {
		hint = "Выполняется…"
	}
	for y, line := range map[int]string{1: status, h - 2: hint} {
		line = wrap(line, w-2)[0]
		cv.text((w-uniseg.StringWidth(line))/2, y, line, normal, [3]int{})
	}
}
