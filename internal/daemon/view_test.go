package daemon

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestLabelTable(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	k := func(v string) *string { return &v }
	for _, tc := range []struct {
		j    store.Job
		want string
	}{
		{store.Job{State: store.Active}, "starting"},
		{store.Job{State: store.Active, TotalBytes: n(100), DoneBytes: n(0)}, "downloading"},
		{store.Job{State: store.Active, DoneBytes: n(5)}, "downloading"},
		{store.Job{State: store.Queued}, "queued"},
		{store.Job{State: store.Paused}, "paused"},
		{store.Job{State: store.RetryWait, ErrorKind: k("rate-limited")}, "retrying"},
		{store.Job{State: store.Seeding}, "seeding"},
		{store.Job{State: store.Done}, "done"},
		{store.Job{State: store.Error, ErrorKind: k("link-expired")}, "link expired"},
		{store.Job{State: store.Error, ErrorKind: k("not-found")}, "not found"},
		{store.Job{State: store.Error, ErrorKind: k("rate-limited")}, "rate limited"},
		{store.Job{State: store.Error, ErrorKind: k("disk-full")}, "disk full"},
		{store.Job{State: store.Error, ErrorKind: k("auth")}, "login needed"},
		{store.Job{State: store.Error, ErrorKind: k("network")}, "network error"},
		{store.Job{State: store.Error, ErrorKind: k("exists")}, "file exists"},
		{store.Job{State: store.Error, ErrorKind: k("dir-missing")}, "folder missing"},
		{store.Job{State: store.Error, ErrorKind: k("http-503")}, "server error 503"},
		{store.Job{State: store.Error, ErrorKind: k("http-unknown")}, "failed"},
		{store.Job{State: store.Error, ErrorKind: k("aria2-30")}, "failed"},
		{store.Job{State: store.Error}, "failed"},
	} {
		if got := Label(&tc.j); got != tc.want {
			kind := "<nil>"
			if tc.j.ErrorKind != nil {
				kind = *tc.j.ErrorKind
			}
			t.Errorf("Label(%s, %s) = %q, want %q", tc.j.State, kind, got, tc.want)
		}
	}
}

// For every state, an action the daemon lists changes the job, and one it
// does not list leaves the job as it was.
func TestActionsMatchManager(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state store.State
		noRef bool
	}{
		{"active", store.Active, false},
		{"queued", store.Queued, false},
		{"queued, not in the engine", store.Queued, true},
		{"paused", store.Paused, false},
		{"retry-wait", store.RetryWait, false},
		{"error", store.Error, false},
		{"seeding", store.Seeding, false},
		{"done", store.Done, false},
	} {
		for _, act := range []string{ActPause, ActResume} {
			r := newRig(t)
			j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
			ref := r.ref(t, j.ID)
			engState := map[store.State]string{store.Active: "active", store.Queued: "waiting", store.Paused: "paused",
				store.Seeding: "active", store.Done: "complete", store.Error: "error", store.RetryWait: "error"}[tc.state]
			r.e.setState(ref, engState)
			before, err := r.st.UpdateJob(bg, j.ID, func(x *store.Job) error {
				x.State = tc.state
				if tc.noRef {
					x.EngineRef = nil
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			listed := slices.Contains(Actions(before), act)
			if act == ActPause {
				err = r.m.Pause(bg, []string{j.ID})
			} else {
				err = r.resume([]string{j.ID})
			}
			if err != nil {
				t.Fatalf("%s: %s: %v", tc.name, act, err)
			}
			after := r.get(t, j.ID)
			changed := after.State != before.State || (after.EngineRef == nil) != (before.EngineRef == nil) ||
				(after.EngineRef != nil && *after.EngineRef != *before.EngineRef)
			if listed != changed {
				t.Errorf("%s: %s listed %v, but the job changed %v (%s -> %s)", tc.name, act, listed, changed, before.State, after.State)
			}
		}
	}
}

// activeAt makes the job active in the fake engine and polls once, so the
// manager has a speed sample for it.
func (r *rig) activeAt(t *testing.T, id string, done, total, down int64) {
	t.Helper()
	r.e.set(r.ref(t, id), func(s *engine.EngineStatus) { s.State, s.Done, s.Total, s.Down = "active", done, total, down })
}

func TestSummaryCountsAndETA(t *testing.T) {
	r := newRig(t)
	a := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	b := r.add(t, AddParams{URIs: []string{"http://example.com/b.iso"}})
	r.add(t, AddParams{URIs: []string{"http://example.com/c.iso"}, StartPaused: true})
	r.activeAt(t, a.ID, 100, 200, 10) // 100 B left at 10 B/s
	r.activeAt(t, b.ID, 100, 400, 30) // 300 B left at 30 B/s
	r.m.poll(bg)
	s := r.m.Snapshot(bg, store.Filter{}).Summary
	if s.Active != 2 || s.Waiting != 1 || s.Attention != 0 || s.Down != 40 || s.ETASeconds == nil || *s.ETASeconds != 10 {
		t.Fatalf("summary %+v (eta %v), want 2 active, 1 waiting, 40 B/s, ETA 10 s", s, s.ETASeconds)
	}
	if s.Continuing != 2 {
		t.Fatalf("summary says %d downloads go on by themselves, want 2 (the paused one does not)", s.Continuing)
	}

	c := r.add(t, AddParams{URIs: []string{"http://example.com/d.iso"}})
	r.activeAt(t, c.ID, 100, 0, 10) // size unknown
	r.m.poll(bg)
	if s := r.m.Snapshot(bg, store.Filter{}).Summary; s.Active != 3 || s.ETASeconds != nil {
		t.Fatalf("summary %+v with an unknown size, want 3 active and no ETA", s)
	}
}

func TestSnapshotDecorated(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	r.activeAt(t, j.ID, 10, 100, 5)
	r.m.poll(bg)
	js := r.m.Snapshot(bg, store.Filter{}).Jobs
	if len(js) != 1 {
		t.Fatalf("%d jobs", len(js))
	}
	g := js[0]
	if g.Label != "downloading" || !slices.Equal(g.Actions, []string{ActPause, ActRemove, ActRefresh, ActOpenFolder, ActLimit}) ||
		g.SpeedDown != 5 || g.ETASeconds == nil || *g.ETASeconds != 18 {
		t.Fatalf("snapshot job: label %q actions %v down %d eta %v", g.Label, g.Actions, g.SpeedDown, g.ETASeconds)
	}
}

// Pausing the last active job sends a frame whose totals say nothing runs,
// and the event's job carries its new label and actions.
func TestLifecycleFrame(t *testing.T) {
	r := newRig(t)
	r.m.SetObservers(1)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	r.activeAt(t, j.ID, 10, 100, 5)
	r.m.poll(bg)
	sub := r.bus.Subscribe(true)
	defer sub.Close()
	if err := r.m.Pause(bg, []string{j.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case f := <-sub.Progress():
		if f.Summary.Active != 0 || f.Summary.Waiting != 1 || f.Summary.Down != 0 || f.Summary.ETASeconds != nil {
			t.Fatalf("frame summary %+v after the last active job paused", f.Summary)
		}
	case <-time.After(time.Second):
		t.Fatal("no frame after pause")
	}
	ev := <-sub.Events()
	if ev.Job == nil || ev.Job.Label != "paused" || !slices.Contains(ev.Job.Actions, ActResume) {
		t.Fatalf("event job %+v", ev.Job)
	}
}

// A publish that found the name taken reports where the file really went.
func TestPayloadPathAfterRenamedPublish(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	wfile(t, filepath.Join(r.dir, "a.iso"), "the user's")
	stageFiles(t, j, map[string]string{"a.iso": "ours"})
	r.complete(t, j, "a.iso")
	js := r.m.Snapshot(bg, store.Filter{IncludeHistory: true}).Jobs
	if want := filepath.Join(r.dir, "a.1.iso"); len(js) != 1 || js[0].Path != want {
		t.Fatalf("snapshot jobs %+v, want one with path %s", js, want)
	}
}

func TestPayloadPathUnfinishedEmpty(t *testing.T) {
	out := "a.iso"
	for _, s := range []store.State{store.Queued, store.Active, store.Paused, store.RetryWait, store.Error, store.Removed} {
		if p := PayloadPath(&store.Job{State: s, Dir: "/dl", Name: "a.iso", Out: &out}); p != "" {
			t.Errorf("%s job: path %q, want none", s, p)
		}
	}
	// A staged job not yet published has its files in staging only.
	if p := PayloadPath(&store.Job{State: store.Seeding, Staged: true, Dir: "/dl", Name: "a.iso", Out: &out}); p != "" {
		t.Errorf("unpublished seeding job: path %q, want none", p)
	}
	if p := PayloadPath(&store.Job{State: store.Done, Name: "a.iso"}); p != "" {
		t.Errorf("job with no folder: path %q, want none", p)
	}
	if p := PayloadPath(&store.Job{State: store.Done, Dir: "/dl", Name: "a.iso", Out: &out}); p != "/dl/a.iso" {
		t.Errorf("done job: path %q, want /dl/a.iso", p)
	}
	pub := &store.Publish{Name: "t.1", Seed: true}
	if p := PayloadPath(&store.Job{State: store.Seeding, Staged: true, Dir: "/dl", Name: "t", Publish: pub}); p != "/dl/t.1" {
		t.Errorf("seeding published torrent: path %q, want /dl/t.1", p)
	}
}

func TestPayloadPathRejectsNonLocal(t *testing.T) {
	for _, name := range []string{"../x", "/etc/passwd", "."} {
		out := name
		if p := PayloadPath(&store.Job{State: store.Done, Dir: "/dl", Name: "a.iso", Out: &out}); p != "" {
			t.Errorf("out %q: path %q, want none", name, p)
		}
		if p := PayloadPath(&store.Job{State: store.Done, Dir: "/dl", Name: name}); p != "" {
			t.Errorf("name %q: path %q, want none", name, p)
		}
		if p := PayloadPath(&store.Job{State: store.Done, Dir: "/dl", Name: "a.iso", Publish: &store.Publish{Name: name}}); p != "" {
			t.Errorf("published name %q: path %q, want none", name, p)
		}
	}
	if p := PayloadPath(&store.Job{State: store.Done, Dir: "/dl"}); p != "" {
		t.Errorf("no name: path %q, want none", p)
	}
}

func TestActionsOpenFolderAndLimit(t *testing.T) {
	for _, tc := range []struct {
		state         store.State
		folder, limit bool
	}{
		{store.Queued, true, true},
		{store.Active, true, true},
		{store.Paused, true, true},
		{store.RetryWait, true, true},
		{store.Error, true, true},
		{store.Seeding, true, true},
		{store.Done, true, false},
		{store.Removed, false, false},
	} {
		a := Actions(&store.Job{State: tc.state, Dir: "/dl", Kind: "http"})
		if got := slices.Contains(a, ActOpenFolder); got != tc.folder {
			t.Errorf("%s: open_folder listed %v, want %v (%v)", tc.state, got, tc.folder, a)
		}
		if got := slices.Contains(a, ActLimit); got != tc.limit {
			t.Errorf("%s: limit listed %v, want %v (%v)", tc.state, got, tc.limit, a)
		}
		if slices.Contains(Actions(&store.Job{State: tc.state, Kind: "http"}), ActOpenFolder) {
			t.Errorf("%s: open_folder listed for a job with no folder", tc.state)
		}
	}
}

func TestMoveActionListed(t *testing.T) {
	for st, want := range map[store.State]bool{
		store.Queued:    true,
		store.Paused:    true,
		store.RetryWait: true,
		store.Active:    false,
		store.Error:     false,
		store.Seeding:   false,
		store.Done:      false,
		store.Removed:   false,
	} {
		r := newRig(t)
		j := r.insert(t, st, "", nil)
		if got := slices.Contains(Actions(j), ActMove); got != want {
			t.Errorf("%s: move listed %v, want %v", st, got, want)
		}
	}
}
