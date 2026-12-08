package demo

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func fixtures() []Feature {
	return []Feature{
		{File: "plain.html", Beat: "plain", Status: "released", Size: 100 << 20, Order: 1},
		{File: "connections.html", Beat: "connections", Status: "released", Size: 200 << 20, Order: 2},
		{File: "refresh.html", Beat: "expired", Status: "released", Size: 150 << 20, Order: 3},
		{File: "restart.html", Beat: "crash", Status: "released", Size: 300 << 20, Order: 4},
		{File: "staging.html", Beat: "staging", Status: "released", Size: 80 << 20, Order: 5},
		{File: "shell.html", Beat: "shell", Status: "released", Size: 10 << 20, Order: 6},
		{File: "browser-capture.html", Beat: "plain", Status: "waiting", Milestone: "v0.2", Size: 50 << 20, Order: 7},
	}
}

func newSim(t *testing.T) *Sim {
	t.Helper()
	s := New(func() time.Time { return epoch })
	s.Load(fixtures())
	return s
}

func TestLoadFeaturesRejects(t *testing.T) {
	for name, in := range map[string]string{
		"bad-beat.html":   `[{"file":"bad-beat.html","beat":"nope","status":"released","size":1}]`,
		"bad-status.html": `[{"file":"bad-status.html","beat":"plain","status":"maybe","size":1}]`,
		"dup.html":        `[{"file":"dup.html","beat":"plain","status":"released","size":1},{"file":"dup.html","beat":"plain","status":"released","size":1}]`,
		"zero.html":       `[{"file":"zero.html","beat":"plain","status":"released","size":0}]`,
	} {
		_, err := LoadFeatures(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err %v, want one naming the entry", name, err)
		}
	}
	if fs, err := LoadFeatures(strings.NewReader(`[{"file":"a","beat":"shell","status":"waiting","size":5}]`)); err != nil || len(fs) != 1 {
		t.Fatalf("valid list: %v %v", fs, err)
	}
}

func TestLoadWaitingJobsAreQueued(t *testing.T) {
	s := newSim(t)
	snap, _ := s.List(context.Background(), false, 0)
	if snap.Summary.Waiting != len(fixtures())+1 {
		t.Fatalf("summary %+v", snap.Summary)
	}
	var found bool
	for _, j := range snap.Jobs {
		if j.Name == "browser-capture.html" {
			found = true
			if j.State != store.Queued || !strings.Contains(j.Label, "v0.2") {
				t.Errorf("job %s %q", j.State, j.Label)
			}
		}
		if j.Name == "plain.html" && strings.Contains(j.Label, "v0.") {
			t.Errorf("released job label %q", j.Label)
		}
	}
	if !found {
		t.Fatal("waiting feature missing")
	}
	if snap.Jobs[0].Name != "hero.webp" {
		t.Errorf("first job %q, want hero.webp", snap.Jobs[0].Name)
	}
	s.Beat("browser-capture.html", 0.5)
	if j := job1(t, s, "browser-capture.html"); j.State != store.Queued {
		t.Errorf("a waiting feature started: %s", j.State)
	}
}

func job1(t *testing.T, s *Sim, name string) *store.Job {
	t.Helper()
	snap, _ := s.List(context.Background(), true, 0)
	for _, j := range snap.Jobs {
		if j.Name == name {
			return j
		}
	}
	t.Fatalf("no job %q", name)
	return nil
}

func TestAdvanceFinishesJob(t *testing.T) {
	s := New(func() time.Time { return epoch })
	x := s.newJob("one.bin", 1<<20, store.Active)
	x.speed = 1 << 20
	x.j.Staged = true
	s.jobs = append(s.jobs, x)
	s.Advance(time.Second)
	if x.j.State != store.Done || *x.j.DoneBytes != 1<<20 {
		t.Fatalf("state %s done %d", x.j.State, *x.j.DoneBytes)
	}
	if x.j.Staged {
		t.Error("a finished job is still staged")
	}
	ev, _, _ := s.Subscribe(context.Background(), true)
	for {
		select {
		case e := <-ev:
			if e.Type == "job.updated" && e.Job.State == store.Done {
				return
			}
		default:
			t.Fatal("no completion event")
		}
	}
}

func TestFeaturesFile(t *testing.T) {
	f, err := os.Open("../../site/src/data/features.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := LoadFeatures(f); err != nil {
		t.Fatal(err)
	}
}

func TestManyConnectionsReachEveryPiece(t *testing.T) {
	x := newPieces(&job{j: &store.Job{Name: "a.bin", TotalBytes: new(int64), DoneBytes: new(int64)}})
	*x.j.TotalBytes = 1000
	*x.j.DoneBytes = 1000
	x.conns = 7
	x.sync()
	for i, p := range x.pieces {
		if !p {
			t.Fatalf("piece %d of %d is undone at 100%%", i, len(x.pieces))
		}
	}
}

func TestSimMove(t *testing.T) {
	s := New(func() time.Time { return epoch })
	var ids []string
	for _, name := range []string{"a.bin", "b.bin", "c.bin"} {
		x := s.newJob(name, 1<<20, store.Queued)
		s.jobs = append(s.jobs, x)
		ids = append(ids, x.j.ID)
	}
	if _, err := s.Move(context.Background(), []string{ids[2]}, "top"); err != nil {
		t.Fatal(err)
	}
	snap, _ := s.List(context.Background(), false, 0)
	var waiting []string
	for _, j := range snap.Jobs {
		if j.State == store.Queued {
			waiting = append(waiting, j.Name)
		}
	}
	if !slices.Equal(waiting, []string{"c.bin", "a.bin", "b.bin"}) {
		t.Fatalf("waiting order %q", waiting)
	}
}
