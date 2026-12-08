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

// MoveResult says which jobs moved and which were skipped: not waiting, or
// already handed to aria2 (an attached aria2 still queues it).
type MoveResult struct {
	Moved   []string `json:"moved"`
	Skipped []string `json:"skipped"`
}

// Move moves waiting jobs (queued, paused, retry-wait) to the top, up one,
// down one or to the bottom of the queue. Several ids keep their relative order.
func (m *Manager) Move(ctx context.Context, ids []string, to string) (MoveResult, error) {
	ctx = context.WithoutCancel(ctx) // see Add
	switch to {
	case "top", "up", "down", "bottom":
	default:
		return MoveResult{}, &BadRequestError{errors.New("move to top, up, down or bottom")}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.st.ListJobs(ctx, store.Filter{States: []store.State{store.Queued, store.Paused, store.RetryWait}})
	if err != nil {
		return MoveResult{}, err
	}
	inList := make(map[string]bool, len(list))
	for _, j := range list {
		inList[j.ID] = true
	}
	pick := make(map[string]bool, len(ids))
	res := MoveResult{Skipped: []string{}}
	for _, id := range ids {
		if inList[id] && !m.released[id] && !pick[id] {
			pick[id] = true
		} else {
			res.Skipped = append(res.Skipped, id)
		}
	}
	lo, hi, err := m.st.PriorityRange(ctx)
	if err != nil {
		return MoveResult{}, err
	}
	pris := reorder(list, pick, to, lo, hi)
	for _, j := range list {
		p, ok := pris[j.ID]
		if !ok {
			continue
		}
		kind, detail := "", ""
		if pick[j.ID] {
			kind, detail = "moved", to
		}
		m.set(ctx, j, kind, detail, func(x *store.Job) { x.Priority = p })
	}
	for _, j := range list {
		if pick[j.ID] {
			res.Moved = append(res.Moved, j.ID)
		}
	}
	return res, nil
}

// reorder returns the new priority of every job whose priority changes;
// list is the waiting jobs in queue order, lo/hi from store.PriorityRange.
func reorder(list []*store.Job, pick map[string]bool, to string, lo, hi int) map[string]int {
	type row struct {
		j   *store.Job
		pri int
	}
	rows := make([]row, len(list))
	for i, j := range list {
		rows[i] = row{j, j.Priority}
	}
	switch to {
	case "top":
		var npick int
		for i := range rows {
			if pick[rows[i].j.ID] {
				npick++
			}
		}
		k := 0
		for i := range rows {
			if pick[rows[i].j.ID] {
				rows[i].pri = lo - npick + k
				k++
			}
		}
	case "bottom":
		k := 0
		for i := range rows {
			if pick[rows[i].j.ID] {
				rows[i].pri = hi + 1 + k
				k++
			}
		}
	case "up":
		for i := 1; i < len(rows); i++ {
			if pick[rows[i].j.ID] && !pick[rows[i-1].j.ID] {
				rows[i], rows[i-1] = rows[i-1], rows[i]
				rows[i].pri, rows[i-1].pri = rows[i-1].pri, rows[i].pri
			}
		}
	case "down":
		for i := len(rows) - 2; i >= 0; i-- {
			if pick[rows[i].j.ID] && !pick[rows[i+1].j.ID] {
				rows[i], rows[i+1] = rows[i+1], rows[i]
				rows[i].pri, rows[i+1].pri = rows[i+1].pri, rows[i].pri
			}
		}
	}
	out := make(map[string]int)
	for _, r := range rows {
		if r.pri != r.j.Priority {
			out[r.j.ID] = r.pri
		}
	}
	return out
}
