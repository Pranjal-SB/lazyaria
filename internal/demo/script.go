package demo

import (
	"math"
	"path"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/supervisor"
)

// Select makes the file's job the first row of its tab, so the details
// pane shows it.
func (s *Sim) Select(file string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.byFile(file); x != nil {
		s.selected = x.j.ID
		s.emit("job.updated", x.j)
	}
}

func (s *Sim) byFile(file string) *job {
	for _, x := range s.jobs {
		if x.feat != nil && x.feat.File == file {
			return x
		}
	}
	return nil
}

// Beat sets the pane to what section file shows at progress p (0 to 1).
// The job's state is a function of file and p alone, not of earlier calls.
// An unknown file, or one the visitor removed, changes nothing.
func (s *Sim) Beat(file string, p float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.byFile(file)
	if x == nil || x.feat.Status == statusWaiting {
		return
	}
	p = min(max(p, 0), 1)
	st := beatState(x.feat.Beat, p)
	s.apply(x, st)
	phase := supervisor.PhaseReady
	if st.engineDown {
		phase = supervisor.PhaseRestarting
	}
	s.setEngine(phase)
	s.emit("job.updated", x.j)
}

// setEngine records the engine phase and tells clients when it changes;
// the caller holds mu.
func (s *Sim) setEngine(phase string) {
	if s.engine != phase {
		s.engine = phase
		s.event(daemon.Event{Type: "engine.state", Data: map[string]any{"phase": phase}})
	}
}

// apply writes st over the job, from the job's fixed identity.
func (s *Sim) apply(x *job, st beatSt) {
	j := x.j
	total := *j.TotalBytes
	done := int64(math.Round(st.frac * float64(total)))
	state := st.state
	if st.frac >= 1 {
		state = store.Done
	}
	j.State, j.DoneBytes = state, &done
	j.ErrorKind, j.ErrorCode, j.ErrorMsg = nil, nil, nil
	j.SpeedDown, j.ETASeconds, j.StartedAt, j.FinishedAt = 0, nil, nil, nil
	j.URIs, j.Staged, j.Dir = []string{baseURL(j.Name)}, st.staged && state != store.Done, dir
	if st.url != "" {
		j.URIs = []string{baseURL(j.Name) + st.url}
	}
	if j.Staged {
		j.Dir = path.Join(dir, ".laria", j.ID)
	}
	if st.errKind != "" {
		kind, code, msg := st.errKind, st.errCode, st.errMsg
		j.ErrorKind, j.ErrorCode, j.ErrorMsg = &kind, &code, &msg
	}
	if state != store.Queued {
		at := s.now().Add(-time.Minute)
		j.StartedAt = &at
	}
	if state == store.Done {
		at := s.now()
		j.FinishedAt = &at
	}
	x.conns = max(st.conns, 1)
	if state == store.Active && !st.engineDown {
		pace := x.speed * (1 + 0.1*math.Sin(st.frac*40))
		secs := int64(float64(total-done) / pace)
		j.SpeedDown, j.ETASeconds = int64(pace), &secs
	}
	x.sync()
}
