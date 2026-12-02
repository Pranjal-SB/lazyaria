package demo

import (
	"math"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/supervisor"
)

// JobID is the id of the job for file, for tui.SelectJob.
func (s *Sim) JobID(file string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.byFile(file); x != nil {
		return x.j.ID, true
	}
	return "", false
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
// A negative p is a section still below the page's position: the job waits.
// The job's state is a function of file and p alone, not of earlier calls.
// An unknown file, a roadmap feature, or a job the visitor acted on
// (pause, resume, refresh, limit, remove) changes nothing.
func (s *Sim) Beat(file string, p float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.byFile(file)
	if x == nil || x.roadmap() || x.free {
		return
	}
	st := beatState(x.feat.Beat, min(max(p, 0), 1))
	if p < 0 { // not reached yet: waiting, though a shell job is already done at 0
		st.frac, st.state = 0, store.Queued
	}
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
	j.URIs, j.Staged = []string{baseURL(j.Name)}, st.staged && state == store.Active
	if st.url != "" {
		j.URIs = []string{baseURL(j.Name) + st.url}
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
