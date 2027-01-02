package tui

import (
	"context"
	"errors"
	"github.com/gdamore/tcell/v2"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
	"testing"
	"time"
)

func TestAsyncRequestsReturnToMenu(t *testing.T) {
	h := t.TempDir()
	if e := profile.InitHome(h); e != nil {
		t.Fatal(e)
	}
	m := classic{home: h, ctx: t.Context(), done: make(chan menuResult, 1)}
	m.pollStatus(true)
	select {
	case s := <-m.statusDone:
		if s.err != nil || !s.full || s.on || s.diag != nil {
			t.Fatal(s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("poll stuck")
	}
	m.archiveRequest("missing", t.TempDir(), engine.ArchiveAction{})
	if !m.busy {
		t.Fatal("archive not marked busy")
	}
	select {
	case r := <-m.done:
		if r.args[0] != "archive" || r.err == nil {
			t.Fatal(r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("archive stuck")
	}
	m.busy = false
	m.requestChanges("missing", nil)
	if !m.busy {
		t.Fatal("changes not marked busy")
	}
	select {
	case r := <-m.done:
		if r.args[0] != "changes" || r.err == nil && r.changes == nil {
			t.Fatal(r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("history stuck")
	}
}

type scriptedScreen struct{ tcell.SimulationScreen }

func (s scriptedScreen) ChannelEvents(ch chan<- tcell.Event, stop <-chan struct{}) {
	defer close(ch)
	for _, event := range []tcell.Event{tcell.NewEventResize(88, 30), tcell.NewEventPaste(true), tcell.NewEventKey(tcell.KeyEnter, 0, 0), tcell.NewEventPaste(false), tcell.NewEventKey(tcell.KeyDown, 0, 0), tcell.NewEventMouse(0, 0, tcell.ButtonNone, 0)} {
		select {
		case ch <- event:
		case <-stop:
			return
		}
	}
}
func TestScreenShutdown(t *testing.T) {
	h := t.TempDir()
	if e := profile.InitHome(h); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if e := Run(ctx, h); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	if e := runScreen(ctx, h, scriptedScreen{tcell.NewSimulationScreen("UTF-8")}); e != nil {
		t.Fatal(e)
	}
}
