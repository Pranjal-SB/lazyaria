package tui

import (
	"context"
	"errors"
	"fmt"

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

func (m Model) pauseAll() tea.Cmd {
	return m.call(textPausedAll, func(ctx context.Context, d Daemon) error { return d.PauseAll(ctx) })
}

// resumeAll resumes everything, or restarts aria2 when it failed: with
// the engine down there is nothing to resume on.
func (m Model) resumeAll() tea.Cmd {
	if m.status.EngineState == supervisor.PhaseFailed {
		return m.call(textRestarting, func(ctx context.Context, d Daemon) error { return d.RestartEngine(ctx) })
	}
	return m.call(textResumedAll, func(ctx context.Context, d Daemon) error { return d.ResumeAll(ctx) })
}

func (m Model) stopSeeding(j *store.Job) tea.Cmd {
	if !allows(j, daemon.ActStopSeeding) {
		return nil
	}
	id := j.ID
	return m.call(fmt.Sprintf(fmtStoppedSeeding, j.Name), func(ctx context.Context, d Daemon) error { return d.StopSeeding(ctx, id) })
}
