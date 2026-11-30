package demo

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// look is what a beat decides about one job.
type look struct {
	State      store.State
	Done       int64
	Err        string
	Kind       string
	URL        string
	Dir        string
	Pieces     []bool
	EngineDown string
}

func snapshot(t *testing.T, s *Sim, file string) look {
	t.Helper()
	x := s.byFile(file)
	if x == nil {
		t.Fatalf("no job %s", file)
	}
	st, _ := s.Status(context.Background())
	l := look{State: x.j.State, Done: *x.j.DoneBytes, URL: x.j.URIs[0], Dir: x.j.Dir, Pieces: slices.Clone(x.pieces), EngineDown: st.EngineState}
	if x.j.ErrorMsg != nil {
		l.Err = *x.j.ErrorMsg
	}
	if x.j.ErrorKind != nil {
		l.Kind = *x.j.ErrorKind
	}
	return l
}

func beatFiles() []string {
	return []string{"plain.html", "connections.html", "refresh.html", "restart.html", "staging.html", "shell.html"}
}

func TestBeatIsAFunctionOfProgress(t *testing.T) {
	for _, f := range beatFiles() {
		fresh := newSim(t)
		fresh.Beat(f, 0.8)
		warm := newSim(t)
		warm.Beat(f, 0.2)
		warm.Beat(f, 0.8)
		if a, b := snapshot(t, fresh, f), snapshot(t, warm, f); !reflect.DeepEqual(a, b) {
			t.Errorf("%s: %+v != %+v", f, a, b)
		}
	}
}

func TestBeatBackwards(t *testing.T) {
	for _, f := range beatFiles() {
		fresh := newSim(t)
		fresh.Beat(f, 0.1)
		back := newSim(t)
		back.Beat(f, 0.95)
		back.Beat(f, 0.1)
		if a, b := snapshot(t, fresh, f), snapshot(t, back, f); !reflect.DeepEqual(a, b) {
			t.Errorf("%s: %+v != %+v", f, a, b)
		}
	}
}

func TestBeatShapes(t *testing.T) {
	s := newSim(t)
	s.Beat("plain.html", 0.6)
	if l := snapshot(t, s, "plain.html"); l.State != store.Done {
		t.Errorf("plain at 0.6: %s", l.State)
	}
	s.Beat("plain.html", 0)
	if l := snapshot(t, s, "plain.html"); l.State != store.Queued || l.Done != 0 {
		t.Errorf("plain at 0: %+v", l)
	}
	s.Beat("shell.html", 0.3)
	if l := snapshot(t, s, "shell.html"); l.State != store.Done {
		t.Errorf("shell: %s", l.State)
	}
	s.Beat("staging.html", 0.3)
	if l := snapshot(t, s, "staging.html"); l.Dir != "/home/demo/Downloads/.laria/"+s.byFile("staging.html").j.ID {
		t.Errorf("staging dir %s", l.Dir)
	}
	s.Beat("staging.html", 0.9)
	if l := snapshot(t, s, "staging.html"); l.Dir != dir || l.State != store.Done {
		t.Errorf("staged done: %+v", l)
	}
	s.Beat("connections.html", 0.3)
	d, _ := s.Details(context.Background(), s.byFile("connections.html").j.ID, 40)
	if len(d.Servers) != 8 {
		t.Errorf("servers %d", len(d.Servers))
	}
	s.Beat("refresh.html", 0.45)
	if l := snapshot(t, s, "refresh.html"); l.State != store.Error || l.Kind != "link-expired" || l.Err != expiredMsg {
		t.Errorf("expired: %+v", l)
	}
	if j := job1(t, s, "refresh.html"); j.Label != "link expired" {
		t.Errorf("label %q", j.Label)
	}
}

func TestExpiredKeepsDonePieces(t *testing.T) {
	s := newSim(t)
	s.Beat("refresh.html", 0.35)
	a := snapshot(t, s, "refresh.html")
	s.Beat("refresh.html", 0.65)
	b := snapshot(t, s, "refresh.html")
	for i, p := range a.Pieces {
		if p && !b.Pieces[i] {
			t.Fatalf("piece %d lost", i)
		}
	}
	if !slices.Contains(a.Pieces, true) || a.URL == b.URL {
		t.Errorf("pieces done %v, urls %q %q", slices.Contains(a.Pieces, true), a.URL, b.URL)
	}
	s.Beat("refresh.html", 0.9)
	if l := snapshot(t, s, "refresh.html"); l.State != store.Done {
		t.Errorf("at 0.9: %s", l.State)
	}
}

func TestCrashEngineState(t *testing.T) {
	s := newSim(t)
	count := func() int { snap, _ := s.List(context.Background(), true, 0); return len(snap.Jobs) }
	s.Beat("restart.html", 0.4)
	down, n := snapshot(t, s, "restart.html"), count()
	s.Beat("restart.html", 0.6)
	up, m := snapshot(t, s, "restart.html"), count()
	if down.EngineDown != "restarting" || up.EngineDown != "ready" || n != m {
		t.Errorf("engine %q then %q, jobs %d then %d", down.EngineDown, up.EngineDown, n, m)
	}
}

func TestBeatAfterVisitorRemovedJob(t *testing.T) {
	s := newSim(t)
	id := s.byFile("refresh.html").j.ID
	if _, _, err := s.Remove(context.Background(), []string{id}, false); err != nil {
		t.Fatal(err)
	}
	s.Beat("refresh.html", 0.5)
	if s.byFile("refresh.html") != nil {
		t.Error("removed job was re-created")
	}
	s.Beat("plain.html", 0.3)
	if l := snapshot(t, s, "plain.html"); l.State != store.Active {
		t.Errorf("other beat: %s", l.State)
	}
}

func TestBeatUnknownFile(t *testing.T) {
	s := newSim(t)
	before, _ := s.List(context.Background(), true, 0)
	s.Beat("nope.html", 0.5)
	s.Select("nope.html")
	after, _ := s.List(context.Background(), true, 0)
	if !reflect.DeepEqual(before.Jobs, after.Jobs) {
		t.Error("an unknown file changed the jobs")
	}
}

func TestSelectListsJobFirst(t *testing.T) {
	s := newSim(t)
	s.Select("shell.html")
	s.Beat("shell.html", 1)
	snap, _ := s.List(context.Background(), true, 0)
	if snap.Jobs[0].Name != "shell.html" {
		t.Errorf("first %q", snap.Jobs[0].Name)
	}
}
