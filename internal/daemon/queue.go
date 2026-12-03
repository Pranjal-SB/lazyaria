package daemon

import (
	"context"
	"errors"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// fillSlots starts waiting downloads, in queue order, until max_concurrent
// downloads run. A slot is an active row that is not publishing, or a
// released job still queued; seeding takes none. Nothing is ever paused to
// make room, so a lower limit only keeps new jobs waiting.
func (m *Manager) fillSlots(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	queued, err := m.st.ListJobs(ctx, store.Filter{States: []store.State{store.Queued}})
	if err != nil {
		m.log.Warn("fill slots: list queued", "err", err)
		return
	}
	active, err := m.st.ListJobs(ctx, store.Filter{States: []store.State{store.Active}})
	if err != nil {
		m.log.Warn("fill slots: list active", "err", err)
		return
	}
	still := make(map[string]bool, len(queued))
	for _, j := range queued {
		still[j.ID] = true
	}
	for id := range m.released {
		if !still[id] {
			delete(m.released, id)
		}
	}
	free := m.s.Load().Downloads.MaxConcurrent - len(m.released)
	for _, j := range active {
		if !publishing(j) {
			free--
		}
	}
	for _, j := range queued {
		if free <= 0 {
			return
		}
		if m.released[j.ID] || j.EngineRef == nil {
			continue
		}
		m.released[j.ID] = true
		restarted, err := m.e.Resume(ctx, refOf(j))
		if engineDown(err) {
			delete(m.released, j.ID)
			return // the next pass tries again
		}
		if err != nil {
			// aria2 no longer knows it (or cannot unpause it): hold it
			// again so it does not block the line.
			delete(m.released, j.ID)
			m.log.Warn("start waiting download", "job", j.ID, "err", err)
			if _, err := m.readd(ctx, j, store.Queued, "readded"); err != nil {
				if engineDown(err) {
					return
				}
				if !errors.Is(err, errDirMissing) { // that one is recorded on the job
					kind, msg := "add-failed", err.Error()
					m.to(ctx, j, store.Error, kind, func(x *store.Job) { x.ErrorKind, x.ErrorMsg, x.RetryAt = &kind, &msg, nil })
				}
			}
			continue
		}
		m.warnRestarted(j.ID, restarted)
		free--
	}
}
