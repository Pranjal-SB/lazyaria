package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// row stores a job (queue order is insertion order) with an aria2 entry in aria2State.
func (r *rig) row(t *testing.T, state store.State, aria2State, ref string, _ int, mod func(*store.Job)) *store.Job {
	t.Helper()
	j := r.insert(t, state, ref, func(j *store.Job) {
		if mod != nil {
			mod(j)
		}
	})
	r.e.setState(engine.EngineRef(ref), aria2State)
	return j
}

func (r *rig) held(t *testing.T, ref string, prio int) *store.Job {
	return r.row(t, store.Queued, "paused", ref, prio, nil)
}

func (r *rig) stateOf(t *testing.T, j *store.Job) store.State { return r.get(t, j.ID).State }

func (r *rig) released(id string) bool {
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	return r.m.released[id]
}

func TestHeldStaysQueued(t *testing.T) {
	r := newRig(t)
	j := r.held(t, "g1", 1)
	r.event("g1", engine.KindPause)
	if r.stateOf(t, j) != store.Queued || r.released(j.ID) {
		t.Fatalf("state %s released %v", r.stateOf(t, j), r.released(j.ID))
	}
}

func TestUserPauseStaysPaused(t *testing.T) {
	for _, st := range []string{"paused", "waiting"} {
		r := newRig(t)
		j := r.row(t, store.Paused, st, "g1", 1, nil)
		r.event("g1", engine.KindPause)
		if got := r.stateOf(t, j); got != store.Paused {
			t.Fatalf("aria2 %s: row %s", st, got)
		}
	}
}

func TestEnginePausedActiveIsHeld(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Active, "paused", "g1", 1, nil)
	r.m.released[j.ID] = true
	r.event("g1", engine.KindPause)
	if r.stateOf(t, j) != store.Queued || r.released(j.ID) {
		t.Fatalf("state %s released %v", r.stateOf(t, j), r.released(j.ID))
	}
}

func TestWaitingQueuedIsReleased(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Queued, "waiting", "g1", 1, nil)
	r.event("g1", engine.KindStart)
	if r.stateOf(t, j) != store.Queued || !r.released(j.ID) {
		t.Fatalf("state %s released %v", r.stateOf(t, j), r.released(j.ID))
	}
}

func TestFillSlotsStartsInOrder(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 2
	var js []*store.Job // insertion order is queue order (priority 1 first)
	for i := range 4 {
		js = append(js, r.held(t, "g"+string(rune('1'+i)), 0))
	}
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 2 || r.e.resumed[0] != "g1" || r.e.resumed[1] != "g2" {
		t.Fatalf("resumed %v", r.e.resumed)
	}
	for i, j := range js {
		want := i < 2
		if r.released(j.ID) != want || r.stateOf(t, j) != store.Queued {
			t.Fatalf("job %d released %v state %s", i, r.released(j.ID), r.stateOf(t, j))
		}
	}
}

func TestFillSlotsTwiceNeverExceeds(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 2
	for i, p := range []int{1, 2, 3} {
		r.held(t, "g"+string(rune('1'+i)), p)
	}
	r.m.fillSlots(bg)
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 2 {
		t.Fatalf("resumed %v", r.e.resumed)
	}
}

func TestFillSlotsCountsDownloadsOnly(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 2
	act := r.row(t, store.Active, "active", "a1", 1, nil)
	for i := range 3 {
		r.row(t, store.Seeding, "active", "s"+string(rune('1'+i)), 2+i, nil)
		r.held(t, "h"+string(rune('1'+i)), 10+i)
	}
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 1 {
		t.Fatalf("resumed %v, want one", r.e.resumed)
	}
	r.get(t, act.ID)
	// The active row now finishes publishing: it no longer takes a slot.
	if _, err := r.st.UpdateJob(bg, act.ID, func(j *store.Job) error { j.Publish = &store.Publish{}; return nil }); err != nil {
		t.Fatal(err)
	}
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 2 {
		t.Fatalf("resumed %v, want two", r.e.resumed)
	}
}

func TestFillSlotsLowerLimitNoPreemption(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 1
	for i := range 3 {
		r.row(t, store.Active, "active", "a"+string(rune('1'+i)), i+1, nil)
	}
	r.m.fillSlots(bg)
	if len(r.e.paused) != 0 || len(r.e.resumed) != 0 {
		t.Fatalf("paused %v resumed %v", r.e.paused, r.e.resumed)
	}
}

func TestFillSlotsSkipsUnstartable(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 1
	bad := r.insert(t, store.Queued, "ghost", nil) // aria2 forgot it
	next := r.held(t, "g2", 2)
	r.m.fillSlots(bg)
	if n := len(r.e.adds); n != 1 || !r.e.adds[n-1].Paused {
		t.Fatalf("adds %+v", r.e.adds)
	}
	if r.stateOf(t, bad) != store.Queued || r.released(bad.ID) {
		t.Fatalf("bad: %s released %v", r.stateOf(t, bad), r.released(bad.ID))
	}
	if !r.released(next.ID) || r.e.resumed[len(r.e.resumed)-1] != "g2" {
		t.Fatalf("next not started: resumed %v", r.e.resumed)
	}
}

func TestFillSlotsSkipsUnreadable(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 1
	gone := t.TempDir()
	r.m.dev = func(d string) (uint64, error) {
		if d == gone {
			return 0, errors.New("gone")
		}
		return 7, nil
	}
	bad := r.insert(t, store.Queued, "ghost", func(j *store.Job) { j.Dir = gone })
	next := r.held(t, "g2", 2)
	r.m.fillSlots(bg)
	if got := r.get(t, bad.ID); got.State != store.Error || got.ErrorKind == nil || *got.ErrorKind != "dir-missing" {
		t.Fatalf("bad: %s %v", got.State, got.ErrorKind)
	}
	if !r.released(next.ID) {
		t.Fatalf("next not started: resumed %v", r.e.resumed)
	}
}

func TestFillSlotsEngineDown(t *testing.T) {
	r := newRig(t)
	a, b := r.held(t, "g1", 1), r.held(t, "g2", 2)
	r.e.resumeErr = map[engine.EngineRef]error{"g1": engine.ErrNotRunning, "g2": engine.ErrNotRunning}
	r.m.fillSlots(bg)
	if len(r.e.adds) != 0 || r.released(a.ID) || r.released(b.ID) {
		t.Fatalf("adds %d released %v %v", len(r.e.adds), r.released(a.ID), r.released(b.ID))
	}
	r.e.resumeErr = nil
	r.m.fillSlots(bg)
	if !r.released(a.ID) || !r.released(b.ID) {
		t.Fatal("not started once the engine is back")
	}
}

func TestRunFillsSlots(t *testing.T) {
	r := newRig(t)
	r.held(t, "g1", 1)
	ctx, cancel := context.WithCancel(bg)
	done := make(chan struct{})
	go func() { r.m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		r.e.mu.Lock()
		n := len(r.e.resumed)
		r.e.mu.Unlock()
		if n > 0 {
			return
		}
	}
	t.Fatal("the held job was not started")
}

func TestSetSettingsWakes(t *testing.T) {
	r := newRig(t)
	select {
	case <-r.m.kick:
	default:
	}
	s := *r.m.s.Load()
	r.m.SetSettings(&s)
	select {
	case <-r.m.kick:
	default:
		t.Fatal("no wake")
	}
}

func TestPollKeepsHeldBytes(t *testing.T) {
	r := newRig(t)
	j := r.held(t, "g1", 1)
	done, total := int64(500), int64(1000)
	if _, err := r.st.UpdateJob(bg, j.ID, func(x *store.Job) error { x.DoneBytes, x.TotalBytes = &done, &total; return nil }); err != nil {
		t.Fatal(err)
	}
	r.m.poll(bg)
	got := r.get(t, j.ID)
	if *got.DoneBytes != 500 || *got.TotalBytes != 1000 {
		t.Fatalf("stored %d/%d", *got.DoneBytes, *got.TotalBytes)
	}
	if _, ok := r.m.prog.last(j.ID); ok {
		t.Fatal("held job has a progress item")
	}
	for _, s := range r.m.Snapshot(bg, store.Filter{}).Jobs {
		if s.ID == j.ID && (*s.DoneBytes != 500 || *s.TotalBytes != 1000) {
			t.Fatalf("snapshot %d/%d", *s.DoneBytes, *s.TotalBytes)
		}
	}
}

func TestRetryReaddsHeld(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	r.fail429(t, j.ID)
	r.m.fireRetry(j.ID)
	if n := len(r.e.adds); !r.e.adds[n-1].Paused || r.stateOf(t, j) != store.Queued {
		t.Fatalf("adds %+v state %s", r.e.adds, r.stateOf(t, j))
	}
}

func TestRecoverModes(t *testing.T) {
	r := newRig(t)
	act := r.insert(t, store.Active, "a1", nil)
	que := r.insert(t, store.Queued, "q1", nil)
	pau := r.insert(t, store.Paused, "p1", nil)
	if err := r.reconcile(); err != nil {
		t.Fatal(err)
	}
	byRef := map[string]engine.AddRequest{}
	for _, a := range r.e.adds {
		byRef[a.GID] = a
	}
	if byRef["a1"].Paused || !byRef["q1"].Paused || !byRef["p1"].Paused || len(r.e.adds) != 3 {
		t.Fatalf("adds %+v", r.e.adds)
	}
	if !r.released(act.ID) || r.released(que.ID) {
		t.Fatalf("released: active %v queued %v", r.released(act.ID), r.released(que.ID))
	}
	if r.stateOf(t, pau) != store.Paused || r.stateOf(t, que) != store.Queued {
		t.Fatal("states changed")
	}
}
