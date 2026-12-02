package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestSelectJobSwitchesTabAndSelects(t *testing.T) {
	a := job(1, "a.iso", store.Active, daemon.ActPause)
	b := job(2, "b.iso", store.Done)
	c := job(3, "c.iso", store.Done)
	d := newFakeDaemon(a, b, c)
	d.snap.Summary = daemon.Summary{Active: 1, Done: 2}
	m := connectedModel(t, 120, 32, d)
	if m.tab != 0 {
		t.Fatalf("starts on tab %d", m.tab)
	}
	m = update(m, SelectJob(c.ID))
	if m.tab != tabOf(store.Done) || m.selectedID() != c.ID {
		t.Fatalf("tab %d selected %q, want tab %d and %q", m.tab, m.selectedID(), tabOf(store.Done), c.ID)
	}
}

func TestRunCallsOnStartWithSend(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Done))
	d.snap.Summary = daemon.Summary{Done: 1}
	o := options(t, d)
	sends := make(chan func(tea.Msg), 2)
	o.OnStart = func(f func(tea.Msg)) { sends <- f }
	o.Output = new(discard)
	o.Program = []tea.ProgramOption{tea.WithInput(nil)}
	done := make(chan struct{})
	go func() { Run(context.Background(), o); close(done) }()
	send := <-sends
	send(tea.QuitMsg{}) // reaches the model: the program ends
	<-done
	if len(sends) != 0 {
		t.Fatal("OnStart called more than once")
	}
}

type discard struct{}

func (*discard) Write(p []byte) (int, error) { return len(p), nil }
