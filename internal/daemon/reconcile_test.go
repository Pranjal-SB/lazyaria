package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestReconcile_IntentRowWithoutGID(t *testing.T) {
	r := newRig(t)
	j := r.insert(t, store.Queued, "", nil)
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 1 {
		t.Fatalf("adds %d, want 1", adds)
	}
	if got := r.get(t, j.ID); got.EngineRef == nil || *got.EngineRef != r.e.adds[0].GID || !gidRe.MatchString(*got.EngineRef) {
		t.Fatalf("ref %v", got.EngineRef)
	}
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 1 {
		t.Fatalf("second reconcile re-added: %d adds", adds)
	}
}

func TestReconcile_ReaddUnknownGID(t *testing.T) {
	r := newRig(t)
	out := "f.bin"
	act := r.insert(t, store.Active, "old1", func(j *store.Job) { j.Out = &out })
	pau := r.insert(t, store.Paused, "old2", func(j *store.Job) {
		j.URIs = []string{"http://example.com/g.bin"}
	})
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if len(r.e.adds) != 2 {
		t.Fatalf("adds %d, want 2", len(r.e.adds))
	}
	byURI := map[string]int{}
	for i, a := range r.e.adds {
		byURI[a.URIs[0]] = i
		if filepath.Dir(a.Dir) != filepath.Join(r.dir, ".laria") {
			t.Fatalf("dir %q, want a staging folder", a.Dir)
		}
	}
	a := r.e.adds[byURI["http://example.com/f.bin"]]
	if a.Out != "f.bin" || a.Paused {
		t.Fatalf("active re-add: out %q paused %v", a.Out, a.Paused)
	}
	if !r.e.adds[byURI["http://example.com/g.bin"]].Paused {
		t.Fatal("paused job re-added running")
	}
	if got := r.get(t, act.ID); *got.EngineRef != "old1" || a.GID != "old1" {
		t.Fatalf("ref %s, gid asked %s: want the stable old1", *got.EngineRef, a.GID)
	}
	if got := r.get(t, pau.ID); got.State != store.Paused {
		t.Fatalf("paused job became %s", got.State)
	}
}

func TestReconcile_ConfirmsBeforeReadd(t *testing.T) {
	r := newRig(t)
	j := r.insert(t, store.Active, "", nil)
	// The engine has it, but List missed it while it moved between buckets.
	r.e.setState("moving", "active")
	ref := "moving"
	r.st.UpdateJob(bg, j.ID, func(x *store.Job) error { x.EngineRef = &ref; return nil })
	r.m.e = listMisses{r.e}
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 0 {
		t.Fatalf("re-added a download the engine still has: %d adds", adds)
	}
}

func TestReconcile_DirMissing(t *testing.T) {
	r := newRig(t)
	started := r.clk.now()
	out := "f.bin"
	// Started, device changed and its files are gone: the drive is not mounted.
	moved := r.insert(t, store.Active, "old1", func(j *store.Job) {
		d := uint64(99)
		j.DirDev, j.StartedAt, j.Out = &d, &started, &out
	})
	gone := r.insert(t, store.Queued, "", func(j *store.Job) { j.Dir = "/nonexistent/x" })
	r.m.dev = func(dir string) (uint64, error) {
		if dir == "/nonexistent/x" {
			return 0, errors.New("no such dir")
		}
		return 7, nil
	}
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 0 {
		t.Fatalf("adds %d, want 0", adds)
	}
	for _, j := range []*store.Job{moved, gone} {
		got := r.get(t, j.ID)
		if got.State != store.Error || *got.ErrorKind != "dir-missing" {
			t.Fatalf("%s: %s %v", j.Dir, got.State, got.ErrorKind)
		}
	}
}

func TestReconcile_DevChangeAloneIsNotMissing(t *testing.T) {
	r := newRig(t)
	started := r.clk.now()
	out := "f.bin"
	withFile := r.insert(t, store.Active, "old1", func(j *store.Job) {
		d := uint64(99)
		j.DirDev, j.StartedAt, j.Out = &d, &started, &out
	})
	wfile(t, filepath.Join(workDir(withFile), "f.bin.aria2"), "x")
	notStarted := r.insert(t, store.Queued, "old2", func(j *store.Job) {
		d := uint64(99)
		j.DirDev = &d
		j.URIs = []string{"http://example.com/g.bin"}
	})
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 2 {
		t.Fatalf("adds %d, want 2", adds)
	}
	for _, j := range []*store.Job{withFile, notStarted} {
		got := r.get(t, j.ID)
		if got.State == store.Error || got.DirDev == nil || *got.DirDev != 7 {
			t.Fatalf("%s: state %s dev %v", j.ID, got.State, got.DirDev)
		}
	}
}

func TestReconcile_AdoptsRunningGID(t *testing.T) {
	r := newRig(t)
	// A crash or timeout right after the engine accepted the add.
	j := r.insert(t, store.Queued, "00000000000000aa", nil)
	r.e.setState("00000000000000aa", "active")
	r.m.e = listMisses{r.e}
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 0 {
		t.Fatalf("adds %d, want 0", adds)
	}
	if got := r.get(t, j.ID); got.State != store.Active || *got.EngineRef != "00000000000000aa" {
		t.Fatalf("state %s ref %s", got.State, *got.EngineRef)
	}
}

func TestReconcile_RemovedResultIsLost(t *testing.T) {
	r := newRig(t)
	j := r.insert(t, store.Active, "old1", nil)
	r.e.setState("old1", "removed")
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 1 || r.get(t, j.ID).State != store.Queued {
		t.Fatalf("adds %d, state %s", adds, r.get(t, j.ID).State)
	}
}

func TestReconcile_StopsWhenEngineDown(t *testing.T) {
	r := newRig(t)
	for range 3 {
		r.insert(t, store.Active, "", nil)
	}
	down := &downEngine{fakeEngine: r.e}
	r.m.e = down
	err := r.m.Reconcile(bg)
	if !errors.Is(err, engine.ErrNotRunning) || down.adds != 1 {
		t.Fatalf("err %v, adds tried %d", err, down.adds)
	}
}

// downEngine lists fine but fails every add as if aria2 just went away.
type downEngine struct {
	*fakeEngine
	adds int
}

func (d *downEngine) Add(context.Context, engine.AddRequest) (engine.EngineRef, error) {
	d.adds++
	return "", engine.ErrNotRunning
}

func TestReconcile_RearmsRetry(t *testing.T) {
	r := newRig(t)
	past := r.clk.now().Add(-time.Minute)
	j := r.insert(t, store.RetryWait, "old1", func(j *store.Job) { j.RetryAt = &past; j.RetryCount = 2 })
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for r.get(t, j.ID).State != store.Queued {
		if time.Now().After(deadline) {
			t.Fatal("re-armed retry did not fire")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := r.get(t, j.ID); got.RetryCount != 2 {
		t.Fatalf("retry count %d, want 2", got.RetryCount)
	}
}

// listMisses is an engine whose List never sees anything, like a page that
// raced a download moving between buckets.
type listMisses struct{ *fakeEngine }

func (listMisses) List(context.Context) ([]engine.EngineStatus, error) { return nil, nil }

func TestAttachRespectsExternalRemove(t *testing.T) {
	r := newRig(t)
	r.m.Attach = true
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	ref := r.ref(t, j.ID)
	r.e.setState(ref, "removed") // someone removed it through aria2 directly
	r.m.poll(bg)
	got := r.get(t, j.ID)
	if got.State != store.Removed || got.RemovedAt == nil || !r.hasEvent(t, j.ID, "removed-externally") {
		t.Fatalf("state %s", got.State)
	}
	if adds, _ := r.e.count(); adds != 1 {
		t.Fatalf("adds %d, want only the first", adds)
	}
}

func TestSupervisedRemovedRowNotReadded(t *testing.T) {
	r := newRig(t)
	j := r.insert(t, store.Removed, "old1", nil)
	r.e.setState("old1", "removed")
	if err := r.m.gone(bg, j, engine.EngineStatus{Ref: "old1", Known: true, State: "removed"}); err != nil {
		t.Fatal(err)
	}
	if adds, _ := r.e.count(); adds != 0 {
		t.Fatalf("adds %d, want 0", adds)
	}
	// A live row with a removed result is still ours to re-add.
	live := r.insert(t, store.Active, "old2", nil)
	r.e.setState("old2", "removed")
	r.m.poll(bg)
	if adds, _ := r.e.count(); adds != 1 || r.get(t, live.ID).State != store.Queued {
		t.Fatalf("adds %d", adds)
	}
}

func TestRetryIntoMissingDir(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	r.fail429(t, j.ID)
	r.m.dev = func(string) (uint64, error) { return 0, errors.New("unmounted") }
	r.m.fireRetry(j.ID)
	got := r.get(t, j.ID)
	if got.State != store.Error || *got.ErrorKind != "dir-missing" || *got.DirDev != 7 {
		t.Fatalf("state %s kind %v dev %v", got.State, got.ErrorKind, got.DirDev)
	}
	if adds, _ := r.e.count(); adds != 1 {
		t.Fatalf("adds %d, want only the first", adds)
	}
}

// The job list leaves the .torrent out; a re-add must still send it.
func TestReconcile_ReaddTorrentSendsMetadata(t *testing.T) {
	r := newRig(t)
	tor := []byte("d4:infod6:lengthi1e4:name1:xee")
	r.insert(t, store.Active, "old1", func(j *store.Job) { j.Kind, j.URIs, j.Torrent = "torrent", nil, tor })
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if len(r.e.adds) != 1 || string(r.e.adds[0].Torrent) != string(tor) {
		t.Fatalf("adds = %+v; want one re-add carrying the .torrent", r.e.adds)
	}
}

// A hand-off starts against the aria2 an earlier lazyaria left running: its
// waiting downloads are paused, its limit raised, and the scheduler decides
// what starts.
func TestReconcileHandOffHoldsWaiting(t *testing.T) {
	r := newRig(t)
	for _, ref := range []string{"a1", "a2"} {
		r.row(t, store.Active, "active", ref, nil)
	}
	var wait []*store.Job
	for _, ref := range []string{"w1", "w2", "w3"} {
		wait = append(wait, r.row(t, store.Queued, "waiting", ref, nil))
	}
	if err := r.reconcile(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"pause:w1", "pause:w2", "pause:w3", "global"}; !slices.Equal(r.e.calls, want) {
		t.Fatalf("calls %v, want %v", r.e.calls, want)
	}
	if len(r.e.globalOpts) != 1 || r.e.globalOpts[0]["max-concurrent-downloads"] != "1000" {
		t.Fatalf("global options %v", r.e.globalOpts)
	}
	for _, j := range wait {
		if r.stateOf(t, j) != store.Queued || r.released(j.ID) {
			t.Fatalf("job %s: state %s released %v", j.ID, r.stateOf(t, j), r.released(j.ID))
		}
	}
	r.m.s.Load().Downloads.MaxConcurrent = 3
	r.m.fillSlots(bg)
	if !slices.Equal(r.e.resumed, []engine.EngineRef{"w1"}) {
		t.Fatalf("resumed %v, want the first queued job", r.e.resumed)
	}
}

// An attached aria2 keeps its own queue: its waiting downloads are released
// and count, and none is ever paused.
func TestReconcileAttachKeepsWaiting(t *testing.T) {
	r := newRig(t)
	r.m.Attach = true
	for _, ref := range []string{"a1", "a2"} {
		r.row(t, store.Active, "active", ref, nil)
	}
	var wait []*store.Job
	for _, ref := range []string{"w1", "w2", "w3"} {
		wait = append(wait, r.row(t, store.Queued, "waiting", ref, nil))
	}
	held := r.row(t, store.Queued, "paused", "h1", nil)
	if err := r.reconcile(); err != nil {
		t.Fatal(err)
	}
	if len(r.e.calls) != 0 {
		t.Fatalf("calls %v, want none", r.e.calls)
	}
	for _, j := range wait {
		if !r.released(j.ID) {
			t.Fatalf("job %s not released", j.ID)
		}
	}
	if r.released(held.ID) {
		t.Fatal("a held job was released")
	}
	r.m.s.Load().Downloads.MaxConcurrent = 5
	r.m.fillSlots(bg)
	if len(r.e.resumed) != 0 {
		t.Fatalf("resumed %v, the released set fills every slot", r.e.resumed)
	}
	if err := r.reconcile(); err != nil {
		t.Fatal(err)
	}
	if len(r.e.paused) != 0 {
		t.Fatalf("paused %v", r.e.paused)
	}
	for _, j := range wait {
		if !r.released(j.ID) {
			t.Fatalf("job %s no longer released", j.ID)
		}
	}
}

func TestReconcileClearsReleased(t *testing.T) {
	r := newRig(t)
	j := r.row(t, store.Queued, "paused", "g1", nil)
	r.m.released[j.ID] = true
	if err := r.reconcile(); err != nil {
		t.Fatal(err)
	}
	if r.released(j.ID) {
		t.Fatal("a stale released entry survived")
	}
}

func TestReconcileFreshEngine(t *testing.T) {
	r := newRig(t)
	act := r.insert(t, store.Active, "old1", nil)
	q := r.insert(t, store.Queued, "old2", nil)
	if err := r.reconcile(); err != nil {
		t.Fatal(err)
	}
	if adds := len(r.e.adds); adds != 2 {
		t.Fatalf("adds %d, want 2", adds)
	}
	if got := r.get(t, act.ID); got.State != store.Queued || !r.released(act.ID) {
		t.Fatalf("active row: state %s released %v", got.State, r.released(act.ID))
	}
	if got := r.get(t, q.ID); got.State != store.Queued || r.released(q.ID) {
		t.Fatalf("queued row: state %s released %v", got.State, r.released(q.ID))
	}
	if r.e.adds[0].Paused || !r.e.adds[1].Paused {
		t.Fatalf("re-add paused %v, %v", r.e.adds[0].Paused, r.e.adds[1].Paused)
	}
	if len(r.e.globalOpts) != 1 || r.e.globalOpts[0]["max-concurrent-downloads"] != "1000" {
		t.Fatalf("global options %v", r.e.globalOpts)
	}
}
