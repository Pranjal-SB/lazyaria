package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// moveMsg is the daemon's reply to a move. The job events refetch the
// list within the debounce, and the selection follows the job id, so a
// moved job only speaks up when it was not moved.
type moveMsg struct {
	num     int64 // the job's number, for the toast
	skipped bool  // the daemon did not move it: it is not waiting
	err     error
}

// moveJob moves the waiting job j to the top, up one, down one or to the
// bottom of the queue, when the daemon allows it.
func (m Model) moveJob(j *store.Job, to string) tea.Cmd {
	if !allows(j, daemon.ActMove) || m.d == nil {
		return nil
	}
	d, id, num := m.d, j.ID, j.Num
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		res, err := d.Move(ctx, []string{id}, to)
		return moveMsg{num: num, skipped: slices.Contains(res.Skipped, id), err: err}
	})
}

// moved shows what a move reply means: nothing when it worked, the
// daemon's message when it failed, a note when the job was not waiting.
func (m Model) moved(msg moveMsg) (Model, tea.Cmd) {
	switch {
	case msg.err != nil:
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	case msg.skipped:
		return m, m.showToast(toast{text: fmt.Sprintf(fmtMoveNotWaiting, msg.num), bad: true})
	}
	return m, nil
}
