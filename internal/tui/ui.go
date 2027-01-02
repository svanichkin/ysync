package tui

import (
	"context"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
)

type entry struct {
	access          profile.FolderAccess
	valid           func(string) bool
	leave           func()
	confirm         string
	dir             string
	name            string
	key, mark, icon string
	tone            [3]int
	child           *column
	field           *string
	run             func()
}
type column struct {
	discard       func()
	conflictQuery []string
	apart         int
	browser       *folderBrowser
	path          string
	minWidth      int
	items         []entry
	pos           int
	nav           int
}

func (c *column) add(name string, next *column, run func()) {
	c.items = append(c.items, entry{name: name, child: next, run: run})
}
func (c *column) current() entry { return c.items[c.pos] }

type classic struct {
	warned             *column
	blinking           *entry
	blinkAt            time.Time
	groups             profile.GroupMap
	copied             *entry
	copyReset          <-chan time.Time
	armed              *entry
	lastError          *logLine
	home               string
	stack              []*column
	hits               []hit
	shift              int
	at                 time.Time
	busy, quit         bool
	done               chan menuResult
	serviceDone        <-chan serviceResult
	serviceKey         string
	serviceFailedUntil time.Time
	statusDone         <-chan serviceStatus
	status             serviceStatus
	ctx                context.Context
	cols               int
}

func (m *classic) top() *column { return m.stack[len(m.stack)-1] }
func (c *column) leaveField() {
	if leave := c.current().leave; leave != nil {
		leave()
	}
}

// Say desk/model/menu.go: hide the required field for alternate phases.
const blinkEvery = 90 * time.Millisecond
const blinkTime = 8 * blinkEvery

func required(value string) bool { return value != "" }

func (c *column) invalidField() *entry {
	for i := range c.items {
		e := &c.items[i]
		if e.valid != nil && !e.valid(strings.TrimSpace(*e.field)) {
			return e
		}
	}
	return nil
}

func (m *classic) blink(e *entry) {
	m.blinking = e
	m.blinkAt = time.Now()
}
func (m *classic) checkFields(c *column) bool {
	if e := c.invalidField(); e != nil {
		m.blink(e)
		return false
	}
	return true
}
func (m *classic) back() { m.tryBack() }
func (m *classic) tryBack() bool {
	m.armed = nil
	if len(m.stack) > 1 {
		old := m.top()
		if m.warned != old && !m.checkFields(old) {
			m.warned = old
			return false
		}
		m.warned = nil
		m.blinking = nil
		old.leaveField()
		if old.discard != nil {
			old.discard()
		}
		if old.browser != nil && len(m.stack) == old.browser.depth+1 {
			old.browser.finish()
			return true
		}
		m.stack = m.stack[:len(m.stack)-1]
		m.slide(old, -1)
		return true
	}
	return false
}
func (m *classic) slide(old *column, dir int) {
	m.shift = dir * (old.width(m.cols)/2 + 7 + m.top().width(m.cols)/2)
	m.at = time.Now()
}
func (m *classic) push(c *column) {
	old := m.top()
	m.stack = append(m.stack, c)
	m.slide(old, 1)
}
func (m *classic) open() {
	c := m.top()
	e := &c.items[c.pos]
	// Leaving an incomplete draft discards no saved item.
	if e.key == "del" && c.discard != nil && c.invalidField() != nil {
		m.back()
		return
	}
	if e.confirm != "" && m.armed != e {
		m.armed = e
		return
	}
	m.armed = nil
	switch {
	case e.dir != "":
		c.browser.enter(e)
	case e.child != nil:
		m.push(e.child)
	case e.run != nil:
		e.run()
	case e.field != nil:
		m.move(1)
	}
}
func (m *classic) move(d int) {
	m.armed = nil
	c := m.top()
	c.leaveField()
	c.pos = (c.pos + d + len(c.items)) % len(c.items)
}
func (m *classic) recordError(err error) {
	m.lastError = &logLine{at: time.Now(), style: errorStyle, text: err.Error()}
}

func (m *classic) message(msg string) {
	c := new(column)
	for _, line := range strings.Split(strings.TrimSpace(msg), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		for _, part := range wrap(line, max(4, m.cols-10)) {
			c.add(part, nil, m.back)
		}
	}
	m.navigation(c, false)
	m.push(c)
}
func (m *classic) key(k *tcell.EventKey) {
	if b := m.top().browser; b != nil {
		switch k.Key() {
		case tcell.KeyEsc:
			b.close()
			return
		case tcell.KeyTab:
			b.input()
			return
		case tcell.KeyRune:
			if k.Rune() == 'x' {
				b.finish()
				return
			}
			if k.Rune() == '/' || k.Rune() == '~' {
				b.input()
			}
		}
	}
	f := m.top().current().field
	if f != nil && (k.Key() == tcell.KeyRune || k.Key() == tcell.KeyBackspace || k.Key() == tcell.KeyBackspace2) {
		m.blinking = nil
		m.warned = nil
	}
	switch k.Key() {
	case tcell.KeyCtrlC:
		m.quit = true
	case tcell.KeyUp, tcell.KeyBacktab:
		m.move(-1)
	case tcell.KeyDown, tcell.KeyTab:
		m.move(1)
	case tcell.KeyEsc, tcell.KeyLeft:
		m.back()
	case tcell.KeyRight:
		if f == nil {
			m.open()
		} else if m.top().current().key == "path" {
			m.open()
		}
	case tcell.KeyEnter:
		m.open()
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if f == nil {
			m.back()
		} else if r := []rune(*f); len(r) > 0 {
			*f = string(r[:len(r)-1])
		}
	case tcell.KeyRune:
		if f != nil {
			*f += string(k.Rune())
		} else if k.Rune() == 'q' || k.Rune() == 'Q' {
			m.quit = true
		} else {
			c := m.top()
			for j := 1; j <= len(c.items); j++ {
				i := (c.pos + j) % len(c.items)
				if strings.HasPrefix(strings.ToLower(c.items[i].name), strings.ToLower(string(k.Rune()))) {
					m.armed = nil
					c.pos = i
					break
				}
			}
		}
	}
}

func Run(ctx context.Context, home string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	return runScreen(ctx, home, s)
}

func runScreen(ctx context.Context, home string, s tcell.Screen) error {
	if err := s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	s.EnableMouse(tcell.MouseButtonEvents)
	s.EnablePaste()
	m := classic{ctx: ctx, home: home}
	m.init()
	events := make(chan tcell.Event, 16)
	stop := make(chan struct{})
	defer close(stop)
	go s.ChannelEvents(events, stop)
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()
	refresh := time.NewTicker(engine.PeerInterval)
	lastFull := time.Now()
	defer refresh.Stop()
	m.applyStatus(true)
	paste := false
	for !m.quit {
		m.draw(s)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-m.copyReset:
			m.copied = nil
			m.copyReset = nil
		case msg := <-m.serviceDone:
			m.finishService(msg)
		case status := <-m.statusDone:
			m.updateStatus(status)
		case msg := <-m.done:
			m.busy = false
			m.finish(msg)
		case now := <-refresh.C:
			if !m.busy && m.serviceDone == nil && m.statusDone == nil {
				full := now.Sub(lastFull) >= 3*time.Second
				m.pollStatus(full)
				if full {
					lastFull = now
				}
			}
		case <-tick.C:
			if m.shift == 0 && m.blinking == nil {
				tick.Stop()
			}
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			switch v := ev.(type) {
			case *tcell.EventPaste:
				paste = v.Start()
				if paste && !m.busy && m.top().browser != nil {
					m.top().browser.input()
				}
			case *tcell.EventKey:
				if !m.busy && (!paste || v.Key() == tcell.KeyRune && m.top().current().field != nil) {
					m.key(v)
				}
			case *tcell.EventMouse:
				if !m.busy {
					m.mouse(v)
				}
			case *tcell.EventResize:
				s.Sync()
			}
		}
		if m.shift != 0 {
			tick.Reset(time.Second / 60)
		} else if m.blinking != nil {
			tick.Reset(blinkEvery / 2)
		} else if m.serviceDone != nil {
			tick.Reset(serviceFrame)
		}
	}
	return nil
}

// Say menus/home.go deleteItem, with the terminal sign from ui/home.go.
func deleteItem(del func()) entry {
	return entry{key: "del", name: "−", tone: [3]int{230, 40, 40}, confirm: tr("DeleteForever"), run: del}
}

func (m *classic) navigation(c *column, root bool, actions ...entry) {
	c.nav = len(c.items)
	c.items = append(c.items, actions...)
	if !root {
		c.add("<", nil, m.back)
	}
	c.add("x", nil, func() {
		if root {
			m.quit = true
			return
		}
		for len(m.stack) > 1 {
			if !m.tryBack() {
				return
			}
		}
	})
	c.items[len(c.items)-1].tone = [3]int{245, 140, 30}
}
func (c *column) slot(i int) int {
	row := i
	if c.nav > 0 && i >= c.nav {
		row++
	}
	if c.apart > 0 && i >= c.apart {
		row++
	}
	return row
}
func (e *entry) indicator(on bool, err error) {
	e.mark = "●"
	switch {
	case err != nil:
		e.tone = [3]int{128, 128, 128}
	case on:
		e.tone = [3]int{40, 200, 70}
		if e.key != "daemon" {
			e.mark = "✓"
		}
	default:
		e.tone = [3]int{230, 40, 40}
		if e.key != "daemon" {
			e.mark = "x"
		}
	}
}

var waitingTone = [3]int{255, 205, 35}

type serviceStatus struct {
	waiting bool
	on      bool
	diag    *engine.Diagnostics
	err     error
	full    bool
}

func readStatus(home string, full bool) serviceStatus {
	state, diag, err := daemon.Snapshot(home)
	return serviceStatus{on: state == "running" || state == "waiting", waiting: state == "waiting", diag: diag, err: err, full: full}
}

// A service manager may take seconds to answer even a status query.
func (m *classic) pollStatus(full bool) {
	ch := make(chan serviceStatus, 1)
	m.statusDone = ch
	home := m.home
	go func() { ch <- readStatus(home, full) }()
}

func (m *classic) updateStatus(status serviceStatus) {
	m.statusDone = nil
	m.status = status
	m.applyStatus(status.full)
}

func (m *classic) applyStatus(full bool) {
	on, diag, err := m.status.on, m.status.diag, m.status.err
	var names map[string]string
	if full {
		if cfg, err := profile.Load(m.home); err == nil {
			names = cfg.Names
			m.refreshGroups(cfg)
		}
	}
	var visit func(*column)
	visit = func(c *column) {
		for i := range c.items {
			e := &c.items[i]
			switch e.key {
			case "daemon":
				e.indicator(on, err)
				if m.status.waiting {
					e.tone = waitingTone
				}
				if m.serviceDone != nil {
					e.tone = [3]int{128, 128, 128}
					continue
				}
				if err == nil && on != (e.child.items[0].name == tr("Stop")) {
					panel := e.child
					selected := panel.current().name
					m.daemonItems(panel, on)
					m.navigation(panel, false)
					for j, item := range panel.items {
						if item.name == selected {
							panel.pos = j
							break
						}
					}
				}
			case "daemon-logs":
				e.mark, e.tone = "", [3]int{}
				if diag != nil && diag.DeniedFolder != "" && m.status.waiting {
					e.mark, e.tone = "!", [3]int{230, 40, 40}
				}
			case "peers":
				e.showConnection(diag)
			case "autostart":
				if !full {
					continue
				}
				e.indicator(daemon.Autostart(m.home, "status"))
			case "finder":
				if !full {
					continue
				}
				e.indicator(engine.FinderSetting(m.home, "status"))
			default:
				if addr, ok := strings.CutPrefix(e.key, "peer:"); ok {
					if name := names[addr]; name != "" {
						e.name = profile.Clean(name)
					}
					e.showConnection(diag)
				}
			}
			if e.child != nil {
				visit(e.child)
			}
		}
	}
	visit(m.stack[0])
}
