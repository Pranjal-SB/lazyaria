package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/supervisor"
)

//lint:ignore ST1005 the footer shows it as a sentence
var errNotConnected = errors.New(textNotConnected)

// call runs one daemon call. The toast says ok when it worked, else the
// daemon's message.
func (m Model) call(ok string, do func(context.Context, Daemon) error) tea.Cmd {
	d := m.d
	return m.cmd(func() tea.Msg {
		if d == nil {
			return doneMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		return doneMsg{note: ok, err: do(ctx, d)}
	})
}

// countIn is how many listed jobs are in one of the states.
func (m Model) countIn(states ...store.State) int {
	n := 0
	for _, j := range m.jobs {
		if slices.Contains(states, j.State) {
			n++
		}
	}
	return n
}

func (m Model) pauseAll() tea.Cmd {
	n := m.countIn(store.Queued, store.Active, store.RetryWait)
	if n == 0 {
		return note(textNothingPause)
	}
	return m.call(plural(n, fmtPausedOne, fmtPausedMany), func(ctx context.Context, d Daemon) error { return d.PauseAll(ctx) })
}

// resumeAll resumes everything, or restarts aria2 when it failed: with
// the engine down there is nothing to resume on.
func (m Model) resumeAll() tea.Cmd {
	if m.status.EngineState == supervisor.PhaseFailed {
		return m.call(textRestarting, func(ctx context.Context, d Daemon) error { return d.RestartEngine(ctx) })
	}
	n := m.countIn(store.Paused)
	if n == 0 {
		return note(textNothingResume)
	}
	return m.call(plural(n, fmtResumedOne, fmtResumedMany), func(ctx context.Context, d Daemon) error { return d.ResumeAll(ctx) })
}

func (m Model) stopSeeding(j *store.Job) tea.Cmd {
	if !allows(j, daemon.ActStopSeeding) {
		return nil
	}
	id := j.ID
	return m.call(fmt.Sprintf(fmtStoppedSeeding, j.Name), func(ctx context.Context, d Daemon) error { return d.StopSeeding(ctx, id) })
}
