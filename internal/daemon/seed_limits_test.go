package daemon

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func (r *rig) torrentRow(t *testing.T, state store.State, opts map[string]string) *store.Job {
	t.Helper()
	return r.insert(t, state, "g"+string(state), func(j *store.Job) {
		j.Kind = "torrent"
		j.Options = opts
	})
}

func eventDetail(t *testing.T, r *rig, id, kind string) string {
	t.Helper()
	evs, err := r.st.Events(bg, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Kind == kind {
			return e.Detail
		}
	}
	return ""
}

func ptr[T any](v T) *T { return &v }

func TestSeedLimitsSentWhileDownloading(t *testing.T) {
	r := newRig(t)
	j := r.torrentRow(t, store.Active, map[string]string{"seed-time": "0", "seed-ratio": "0"})
	if err := r.m.SetSeedLimits(bg, []string{j.ID}, ptr(1.5), ptr(30)); err != nil {
		t.Fatal(err)
	}
	if len(r.e.setOpts) != 1 || len(r.e.setOpts[0]) != 2 || r.e.setOpts[0]["seed-ratio"] != "1.5" || r.e.setOpts[0]["seed-time"] != "30" {
		t.Fatalf("SetOptions calls %v", r.e.setOpts)
	}
	got := r.get(t, j.ID).Options
	if got["seed-ratio"] != "1.5" || got["seed-time"] != "30" {
		t.Fatalf("stored options %v", got)
	}
	if d := eventDetail(t, r, j.ID, "seed-limits"); d != "ratio=1.5 minutes=30" {
		t.Fatalf("event detail %q", d)
	}
}

func TestSeedLimitsSeeding(t *testing.T) {
	r := newRig(t)
	j := r.torrentRow(t, store.Seeding, map[string]string{"seed-time": "10", "seed-ratio": "2"})
	if err := r.m.SetSeedLimits(bg, []string{j.ID}, nil, ptr(45)); err != nil {
		t.Fatal(err)
	}
	if len(r.e.setOpts) != 1 || len(r.e.setOpts[0]) != 1 || r.e.setOpts[0]["seed-time"] != "45" {
		t.Fatalf("SetOptions calls %v", r.e.setOpts)
	}
	if got := r.get(t, j.ID).Options; got["seed-ratio"] != "2" || got["seed-time"] != "45" {
		t.Fatalf("stored options %v", got)
	}
}

func TestSeedLimitsUnchanged(t *testing.T) {
	r := newRig(t)
	j := r.torrentRow(t, store.Active, map[string]string{"seed-time": "30", "seed-ratio": "1.5"})
	if err := r.m.SetSeedLimits(bg, []string{j.ID}, ptr(1.5), ptr(30)); err != nil {
		t.Fatal(err)
	}
	if len(r.e.setOpts) != 0 || r.hasEvent(t, j.ID, "seed-limits") {
		t.Fatalf("unchanged limits reached the engine or the log: %v", r.e.setOpts)
	}
}

func TestSeedLimitsNotHeld(t *testing.T) {
	for _, st := range []store.State{store.Error, store.RetryWait} {
		r := newRig(t)
		j := r.torrentRow(t, st, map[string]string{})
		if err := r.m.SetSeedLimits(bg, []string{j.ID}, ptr(2.0), nil); err != nil {
			t.Fatal(err)
		}
		if len(r.e.setOpts) != 0 {
			t.Fatalf("%s: engine called %v", st, r.e.setOpts)
		}
		if got := r.get(t, j.ID).Options["seed-ratio"]; got != "2" {
			t.Fatalf("%s: stored ratio %q", st, got)
		}
	}
}

func TestSeedLimitsRefused(t *testing.T) {
	r := newRig(t)
	done := r.torrentRow(t, store.Done, map[string]string{})
	http := r.insert(t, store.Active, "ghttp", nil)
	live := r.torrentRow(t, store.Active, map[string]string{})
	for _, tc := range []struct {
		name    string
		id      string
		ratio   *float64
		minutes *int
		want    string
	}{
		{"done", done.ID, ptr(1.0), nil, "finished"},
		{"http", http.ID, ptr(1.0), nil, "not a torrent"},
		{"neither", live.ID, nil, nil, "give --ratio"},
		{"negative ratio", live.ID, ptr(-1.0), nil, "cannot be negative"},
		{"negative minutes", live.ID, nil, ptr(-1), "cannot be negative"},
	} {
		err := r.m.SetSeedLimits(bg, []string{tc.id}, tc.ratio, tc.minutes)
		var br *BadRequestError
		if !errors.As(err, &br) || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want BadRequestError with %q", tc.name, err, tc.want)
		}
	}
	if !strings.Contains(r.m.SetSeedLimits(bg, []string{done.ID}, ptr(1.0), nil).Error(), "#") {
		t.Fatal("message does not name the job number")
	}
	if len(r.e.setOpts) != 0 || len(r.get(t, live.ID).Options) != 0 || len(r.get(t, done.ID).Options) != 0 {
		t.Fatal("a refused call stored or sent something")
	}
}

func TestActionsSeedLimits(t *testing.T) {
	for _, kind := range []string{"torrent", "magnet", "http"} {
		for _, st := range []store.State{store.Queued, store.Active, store.Paused, store.RetryWait, store.Error, store.Seeding, store.Done, store.Removed} {
			want := kind != "http" && st != store.Done && st != store.Removed
			if got := slices.Contains(Actions(&store.Job{State: st, Kind: kind}), ActSeedLimits); got != want {
				t.Errorf("%s %s: seed_limits listed %v, want %v", kind, st, got, want)
			}
		}
	}
}
