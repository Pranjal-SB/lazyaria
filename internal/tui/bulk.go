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

// bulk runs one all-jobs call, counting the jobs it covers from the daemon's
// own list: the rows on screen can trail a change by a moment, and a key
// pressed right after pause all must not be told there is nothing to resume.
func (m Model) bulk(states []store.State, one, many, none string, do func(context.Context, Daemon) error) tea.Cmd {
	d, limit := m.d, m.limit()
	return m.cmd(func() tea.Msg {
		if d == nil {
			return doneMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		snap, err := d.List(ctx, true, limit)
		if err != nil {
			return doneMsg{err: err}
		}
		n := 0
		for _, j := range snap.Jobs {
			if slices.Contains(states, j.State) {
				n++
			}
		}
		if n == 0 {
			return doneMsg{note: none}
		}
		return doneMsg{note: plural(n, one, many), err: do(ctx, d)}
	})
}

func (m Model) pauseAll() tea.Cmd {
	return m.bulk([]store.State{store.Queued, store.Active, store.RetryWait}, fmtPausedOne, fmtPausedMany, textNothingPause,
		func(ctx context.Context, d Daemon) error { return d.PauseAll(ctx) })
}

// resumeAll resumes everything, or restarts aria2 when it failed: with
// the engine down there is nothing to resume on.
func (m Model) resumeAll() tea.Cmd {
	if m.status.EngineState == supervisor.PhaseFailed {
		return m.call(textRestarting, func(ctx context.Context, d Daemon) error { return d.RestartEngine(ctx) })
	}
	return m.bulk([]store.State{store.Paused}, fmtResumedOne, fmtResumedMany, textNothingResume,
		func(ctx context.Context, d Daemon) error { return d.ResumeAll(ctx) })
}

func (m Model) stopSeeding(j *store.Job) tea.Cmd {
	if !allows(j, daemon.ActStopSeeding) {
		return nil
	}
	id := j.ID
	return m.call(fmt.Sprintf(fmtStoppedSeeding, j.Name), func(ctx context.Context, d Daemon) error { return d.StopSeeding(ctx, id) })
}
