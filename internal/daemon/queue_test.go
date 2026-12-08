package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// row stores a job (queue order is insertion order) with an aria2 entry in aria2State.
func (r *rig) row(t *testing.T, state store.State, aria2State, ref string, mod func(*store.Job)) *store.Job {
	t.Helper()
	j := r.insert(t, state, ref, func(j *store.Job) {
		if mod != nil {
			mod(j)
		}
	})
	r.e.setState(engine.EngineRef(ref), aria2State)
	return j
}

func (r *rig) held(t *testing.T, ref string) *store.Job {
	return r.row(t, store.Queued, "paused", ref, nil)
}

// order puts js in queue order (first = priority 1) through the store, so a
// test can make queue order differ from insertion order.
func (r *rig) order(t *testing.T, js ...*store.Job) {
	t.Helper()
	for pass := range 2 { // priorities are unique: move clear of the old ones first
		for i, j := range js {
			if _, err := r.st.UpdateJob(bg, j.ID, func(x *store.Job) error { x.Priority = 1000*(1-pass) + i + 1; return nil }); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (r *rig) stateOf(t *testing.T, j *store.Job) store.State { return r.get(t, j.ID).State }

func (r *rig) released(id string) bool {
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	return r.m.released[id]
}

func TestHeldStaysQueued(t *testing.T) {
	r := newRig(t)
	j := r.held(t, "g1")
	r.event("g1", engine.KindPause)
	if r.stateOf(t, j) != store.Queued || r.released(j.ID) {
		t.Fatalf("state %s released %v", r.stateOf(t, j), r.released(j.ID))
	}
}

func TestUserPauseStaysPaused(t *testing.T) {
	for _, st := range []string{"paused", "waiting"} {
		r := newRig(t)
		j := r.row(t, store.Paused, st, "g1", nil)
		r.event("g1", engine.KindPause)
		if got := r.stateOf(t, j); got != store.Paused {
			t.Fatalf("aria2 %s: row %s", st, got)
		}
	}
}

func TestEnginePausedActiveIsHeld(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Active, "paused", "g1", nil)
	r.m.released[j.ID] = true
	r.event("g1", engine.KindPause)
	if r.stateOf(t, j) != store.Queued || r.released(j.ID) {
		t.Fatalf("state %s released %v", r.stateOf(t, j), r.released(j.ID))
	}
}

func TestWaitingQueuedIsReleased(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Queued, "waiting", "g1", nil)
	r.event("g1", engine.KindStart)
	if r.stateOf(t, j) != store.Queued || !r.released(j.ID) {
		t.Fatalf("state %s released %v", r.stateOf(t, j), r.released(j.ID))
	}
}

func TestFillSlotsStartsInOrder(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 2
	var js []*store.Job
	for i := range 4 {
		js = append(js, r.held(t, "g"+string(rune('1'+i))))
	}
	r.order(t, js[3], js[2], js[1], js[0]) // the last one inserted goes first
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 2 || r.e.resumed[0] != "g4" || r.e.resumed[1] != "g3" {
		t.Fatalf("resumed %v", r.e.resumed)
	}
	for i, j := range js {
		want := i >= 2
		if r.released(j.ID) != want || r.stateOf(t, j) != store.Queued {
			t.Fatalf("job %d released %v state %s", i, r.released(j.ID), r.stateOf(t, j))
		}
	}
}

func TestFillSlotsTwiceNeverExceeds(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 2
	for i := range 3 {
		r.held(t, "g"+string(rune('1'+i)))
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
	act := r.row(t, store.Active, "active", "a1", nil)
	for i := range 3 {
		r.row(t, store.Seeding, "active", "s"+string(rune('1'+i)), nil)
		r.held(t, "h"+string(rune('1'+i)))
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
		r.row(t, store.Active, "active", "a"+string(rune('1'+i)), nil)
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
	next := r.held(t, "g2")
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
	next := r.held(t, "g2")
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
	a, b := r.held(t, "g1"), r.held(t, "g2")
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
	r.held(t, "g1")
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
	j := r.held(t, "g1")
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

// A job the scheduler released is running in aria2; a later pass must not
// unpause it again (aria2 would refuse, and the re-add restarts it).
func TestReleasedJobIsNotUnpausedAgain(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Paused, "paused", "g1", nil)
	if err := r.resume([]string{j.ID}); err != nil {
		t.Fatal(err)
	}
	if r.released(j.ID) || len(r.e.resumed) != 0 {
		t.Fatalf("resume started the job: resumed %v released %v", r.e.resumed, r.released(j.ID))
	}
	r.m.fillSlots(bg)
	r.m.fillSlots(bg)
	if len(r.e.adds) != 0 || len(r.e.resumed) != 1 || !r.released(j.ID) {
		t.Fatalf("adds %d resumed %v released %v", len(r.e.adds), r.e.resumed, r.released(j.ID))
	}
}

// Resuming a paused job only puts it back in line; the engine is not called.
func TestResumePausedOnlyQueues(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Paused, "paused", "g1", nil)
	before := r.get(t, j.ID)
	if err := r.m.Resume(bg, []string{j.ID}); err != nil {
		t.Fatal(err)
	}
	got := r.get(t, j.ID)
	if got.State != store.Queued || got.Priority != before.Priority {
		t.Fatalf("state %s priority %d, want queued priority %d", got.State, got.Priority, before.Priority)
	}
	if len(r.e.resumed) != 0 || len(r.e.adds) != 0 {
		t.Fatalf("engine resumed %v adds %v", r.e.resumed, r.e.adds)
	}
	if r.released(j.ID) {
		t.Fatal("a queued job is not released before the scheduler starts it")
	}
}

// The resumed job waits for a free slot and keeps its place in the line.
func TestResumedJobWaitsForSlot(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 1
	act := r.row(t, store.Active, "active", "a1", func(j *store.Job) { j.Staged = false })
	paused := r.row(t, store.Paused, "paused", "g1", nil)
	held := r.held(t, "g2")
	r.order(t, paused, held)
	if err := r.m.Resume(bg, []string{paused.ID}); err != nil {
		t.Fatal(err)
	}
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 0 {
		t.Fatalf("resumed %v, want none while the slot is taken", r.e.resumed)
	}
	r.e.setState("a1", "complete")
	r.event("a1", engine.KindComplete)
	if got := r.stateOf(t, act); got == store.Active {
		t.Fatalf("state %s, want the active job finished", got)
	}
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 1 || r.e.resumed[0] != "g1" {
		t.Fatalf("resumed %v, want the resumed job first", r.e.resumed)
	}
}

// Resuming all paused jobs keeps queue order when the slots open.
func TestResumeAllKeepsOrder(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 3
	a := r.row(t, store.Paused, "paused", "g1", nil)
	b := r.row(t, store.Paused, "paused", "g2", nil)
	c := r.row(t, store.Paused, "paused", "g3", nil)
	r.order(t, b, c, a) // priorities 1, 2, 3
	if err := r.m.ResumeAll(bg); err != nil {
		t.Fatal(err)
	}
	for _, j := range []*store.Job{a, b, c} {
		if got := r.stateOf(t, j); got != store.Queued {
			t.Fatalf("state %s, want queued", got)
		}
	}
	r.m.fillSlots(bg)
	want := []engine.EngineRef{"g2", "g3", "g1"}
	if len(r.e.resumed) != len(want) {
		t.Fatalf("resumed %v, want %v", r.e.resumed, want)
	}
	for i := range want {
		if r.e.resumed[i] != want[i] {
			t.Fatalf("resumed %v, want %v", r.e.resumed, want)
		}
	}
}

func TestPauseHeldIsDatabaseOnly(t *testing.T) {
	r := newRig(t)
	j := r.held(t, "g1")
	if err := r.m.Pause(bg, []string{j.ID}); err != nil {
		t.Fatal(err)
	}
	if got := r.stateOf(t, j); got != store.Paused {
		t.Fatalf("state %s, want paused", got)
	}
	if len(r.e.paused) != 0 {
		t.Fatalf("engine paused %v", r.e.paused)
	}
}

func TestPauseAllHeldCheap(t *testing.T) {
	r := newRig(t)
	for i := range 50 {
		r.held(t, "g"+strconv.Itoa(i))
	}
	if err := r.m.PauseAll(bg); err != nil {
		t.Fatal(err)
	}
	if len(r.e.paused) != 0 {
		t.Fatalf("engine paused %v", r.e.paused)
	}
}

func TestPauseReleased(t *testing.T) {
	r := newRig(t)
	q := r.held(t, "g1")
	a := r.row(t, store.Active, "active", "g2", nil)
	r.m.released[q.ID] = true
	r.m.released[a.ID] = true
	if err := r.m.Pause(bg, []string{q.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if len(r.e.paused) != 2 || r.e.paused[0] != "g1" || r.e.paused[1] != "g2" {
		t.Fatalf("engine paused %v", r.e.paused)
	}
	if r.released(q.ID) || r.released(a.ID) {
		t.Fatal("a paused job stays released")
	}
	if r.stateOf(t, q) != store.Paused || r.stateOf(t, a) != store.Paused {
		t.Fatal("jobs not paused")
	}
}

// Resuming an errored job re-adds it held for the scheduler, as before.
func TestResumeErrorReaddsHeld(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Error, "error", "g1", nil)
	if err := r.m.Resume(bg, []string{j.ID}); err != nil {
		t.Fatal(err)
	}
	if n := len(r.e.adds); n != 1 || !r.e.adds[n-1].Paused {
		t.Fatalf("adds %+v, want one held add", r.e.adds)
	}
	if got := r.stateOf(t, j); got != store.Queued {
		t.Fatalf("state %s, want queued", got)
	}
}

func TestNeverMoreThanMaxConcurrent(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 2
	var js []*store.Job
	for i := range 5 {
		j := r.add(t, AddParams{URIs: []string{"http://example.com/" + string(rune('a'+i)) + ".iso"}})
		if _, err := r.st.UpdateJob(bg, j.ID, func(x *store.Job) error { x.Staged = false; return nil }); err != nil {
			t.Fatal(err)
		}
		js = append(js, j)
	}
	if len(r.e.resumed) != 0 {
		t.Fatalf("adds started downloads: %v", r.e.resumed)
	}
	r.m.fillSlots(bg)
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 2 {
		t.Fatalf("resumed %v, want two", r.e.resumed)
	}
	for _, j := range js[:2] {
		ref := r.ref(t, j.ID)
		r.e.setState(ref, "active")
		r.event(ref, engine.KindStart)
		if got := r.stateOf(t, j); got != store.Active {
			t.Fatalf("job %s: state %s, want active", j.ID, got)
		}
	}
	for _, j := range js[2:] {
		if r.stateOf(t, j) != store.Queued || r.released(j.ID) {
			t.Fatalf("held job %s: state %s released %v", j.ID, r.stateOf(t, j), r.released(j.ID))
		}
	}
	ref := r.ref(t, js[0].ID)
	r.e.setState(ref, "complete")
	r.event(ref, engine.KindComplete)
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 3 || r.e.resumed[2] != r.ref(t, js[2].ID) {
		t.Fatalf("resumed %v, want the next by priority", r.e.resumed)
	}
	if !r.released(js[2].ID) {
		t.Fatal("the next job was not released")
	}
}

func TestReorder(t *testing.T) {
	mk := func() []*store.Job {
		var list []*store.Job
		for i, id := range []string{"a", "b", "c", "d", "e"} {
			list = append(list, &store.Job{ID: id, Priority: i + 1})
		}
		return list
	}
	for _, tc := range []struct {
		name string
		pick []string
		to   string
		want map[string]int
	}{
		{"top one", []string{"d"}, "top", map[string]int{"d": 0}},
		{"top two", []string{"b", "d"}, "top", map[string]int{"b": -1, "d": 0}},
		{"bottom two", []string{"a", "c"}, "bottom", map[string]int{"a": 6, "c": 7}},
		{"up one", []string{"c"}, "up", map[string]int{"b": 3, "c": 2}},
		{"up two", []string{"b", "c"}, "up", map[string]int{"b": 1, "c": 2, "a": 3}},
		{"up at the top", []string{"a"}, "up", map[string]int{}},
		{"down at the bottom", []string{"e"}, "down", map[string]int{}},
		{"down two", []string{"a", "b"}, "down", map[string]int{"c": 1, "a": 2, "b": 3}},
	} {
		pick := map[string]bool{}
		for _, id := range tc.pick {
			pick[id] = true
		}
		got := reorder(mk(), pick, tc.to, 1, 5)
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: reorder = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMoveTopStartsNext(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Downloads.MaxConcurrent = 1
	act := r.row(t, store.Active, "active", "a1", nil)
	var held []*store.Job
	for i := range 3 {
		held = append(held, r.held(t, fmt.Sprintf("p%d", i+1)))
	}
	res, err := r.m.Move(bg, []string{held[2].ID}, "top")
	if err != nil || !slices.Equal(res.Moved, []string{held[2].ID}) || len(res.Skipped) != 0 {
		t.Fatalf("Move = %+v, %v", res, err)
	}
	// The running download finishes; the moved one takes the slot next.
	if _, err := r.st.UpdateJob(bg, act.ID, func(j *store.Job) error { j.State = store.Done; return nil }); err != nil {
		t.Fatal(err)
	}
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 1 || r.e.resumed[0] != "p3" {
		t.Fatalf("resumed %v, want p3", r.e.resumed)
	}
}

func TestMoveSkipsNotWaiting(t *testing.T) {
	r := newRig(t)
	var ids []string
	for _, row := range []struct {
		state store.State
		ref   string
	}{{store.Active, "a1"}, {store.Done, "d1"}, {store.Removed, "r1"}} {
		ids = append(ids, r.row(t, row.state, "complete", row.ref, nil).ID)
	}
	rel := r.held(t, "q1")
	r.m.mu.Lock()
	r.m.released[rel.ID] = true
	r.m.mu.Unlock()
	before := r.get(t, rel.ID).Priority
	ids = append(ids, "nope", rel.ID)
	res, err := r.m.Move(bg, ids, "top")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Skipped, ids) || len(res.Moved) != 0 {
		t.Fatalf("Move = %+v", res)
	}
	if j := r.get(t, rel.ID); j.State != store.Queued || j.Priority != before {
		t.Fatalf("queued row changed: %s priority %d, want %d", j.State, j.Priority, before)
	}
}

func TestMoveKeepsPlaceAfterResume(t *testing.T) {
	r := newRig(t)
	var js []*store.Job
	for i := range 3 {
		js = append(js, r.held(t, fmt.Sprintf("p%d", i+1)))
	}
	first := func() string {
		t.Helper()
		q, err := r.st.ListJobs(bg, store.Filter{States: []store.State{store.Queued, store.Paused, store.RetryWait}})
		if err != nil {
			t.Fatal(err)
		}
		return q[0].ID
	}
	if _, err := r.m.Move(bg, []string{js[2].ID}, "top"); err != nil {
		t.Fatal(err)
	}
	if got := first(); got != js[2].ID {
		t.Fatalf("first %q, want the moved job", got)
	}
	if err := r.m.Pause(bg, []string{js[2].ID}); err != nil {
		t.Fatal(err)
	}
	if err := r.resume([]string{js[2].ID}); err != nil {
		t.Fatal(err)
	}
	if got := first(); got != js[2].ID {
		t.Fatalf("after pause and resume, first %q", got)
	}
	r.fail429(t, js[2].ID)
	if got := r.get(t, js[2].ID).State; got != store.RetryWait {
		t.Fatalf("state %s, want retry-wait", got)
	}
	r.m.fireRetry(js[2].ID)
	if got := first(); got != js[2].ID {
		t.Fatalf("after the retry, first %q", got)
	}
}

func TestMovePrioritiesUnique(t *testing.T) {
	r := newRig(t)
	var js []*store.Job
	for i := range 5 {
		js = append(js, r.held(t, fmt.Sprintf("p%d", i+1)))
	}
	for _, mv := range []struct {
		ids []string
		to  string
	}{
		{[]string{js[0].ID}, "bottom"},
		{[]string{js[4].ID, js[3].ID}, "top"},
		{[]string{js[1].ID}, "down"},
		{[]string{js[2].ID}, "up"},
	} {
		if _, err := r.m.Move(bg, mv.ids, mv.to); err != nil {
			t.Fatal(err)
		}
	}
	q, err := r.st.ListJobs(bg, store.Filter{States: []store.State{store.Queued, store.Paused, store.RetryWait}})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]string{}
	for _, j := range q {
		if prev, ok := seen[j.Priority]; ok {
			t.Fatalf("%s and %s share priority %d", prev, j.ID, j.Priority)
		}
		seen[j.Priority] = j.ID
	}
}

func TestMoveBadDirection(t *testing.T) {
	r := newRig(t)
	j := r.held(t, "p1")
	res, err := r.m.Move(bg, []string{j.ID}, "sideways")
	var bad *BadRequestError
	if !errors.As(err, &bad) || bad.Error() != "move to top, up, down or bottom" {
		t.Fatalf("err %v, want a bad request naming the directions", err)
	}
	if len(res.Moved) != 0 || len(res.Skipped) != 0 {
		t.Fatalf("Move = %+v", res)
	}
}

func TestMoveEvents(t *testing.T) {
	r := newRig(t)
	sub := r.bus.Subscribe(false)
	defer sub.Close()
	a, b, c := r.held(t, "a1"), r.held(t, "b1"), r.held(t, "c1")
	if _, err := r.m.Move(bg, []string{c.ID}, "up"); err != nil {
		t.Fatal(err)
	}
	evs, err := r.st.Events(bg, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(evs, func(e store.Event) bool { return e.Kind == "moved" && e.Detail == "up" }) {
		t.Fatalf("the moved job's events %+v, want moved/up", evs)
	}
	for _, id := range []string{a.ID, b.ID} {
		evs, err := r.st.Events(bg, id)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(evs, func(e store.Event) bool { return e.Kind == "moved" }) {
			t.Fatalf("the neighbour got a moved event: %+v", evs)
		}
	}
	updated := false
	for {
		select {
		case e := <-sub.Events():
			if e.Type == "job.updated" && e.Job != nil && e.Job.ID == b.ID {
				updated = true
			}
		default:
			if !updated {
				t.Fatal("no job.updated reached the bus for the neighbour")
			}
			return
		}
	}
}
