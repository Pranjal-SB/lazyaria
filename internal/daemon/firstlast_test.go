package daemon

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestFirstLastOn(t *testing.T) {
	r := newRig(t)
	j := r.torrentRow(t, store.Active, map[string]string{"seed-time": "0"})
	if err := r.m.SetFirstLast(bg, []string{j.ID}, true); err != nil {
		t.Fatal(err)
	}
	if len(r.e.setOpts) != 1 || len(r.e.setOpts[0]) != 1 || r.e.setOpts[0]["bt-prioritize-piece"] != "head,tail" {
		t.Fatalf("SetOptions calls %v", r.e.setOpts)
	}
	if got := r.get(t, j.ID).Options["bt-prioritize-piece"]; got != "head,tail" {
		t.Fatalf("stored option %q", got)
	}
	if d := eventDetail(t, r, j.ID, "first-last"); d != "on" {
		t.Fatalf("event detail %q", d)
	}
}

func TestFirstLastOff(t *testing.T) {
	r := newRig(t)
	j := r.torrentRow(t, store.Active, map[string]string{"bt-prioritize-piece": "head,tail"})
	if err := r.m.SetFirstLast(bg, []string{j.ID}, false); err != nil {
		t.Fatal(err)
	}
	if len(r.e.setOpts) != 1 || len(r.e.setOpts[0]) != 1 {
		t.Fatalf("SetOptions calls %v", r.e.setOpts)
	}
	if v, ok := r.e.setOpts[0]["bt-prioritize-piece"]; !ok || v != "" {
		t.Fatalf("SetOptions got %v, want an empty value", r.e.setOpts[0])
	}
	if _, ok := r.get(t, j.ID).Options["bt-prioritize-piece"]; ok {
		t.Fatal("option still stored")
	}
	if d := eventDetail(t, r, j.ID, "first-last"); d != "off" {
		t.Fatalf("event detail %q", d)
	}
}

func TestFirstLastUnchanged(t *testing.T) {
	r := newRig(t)
	on := r.torrentRow(t, store.Active, map[string]string{"bt-prioritize-piece": "head,tail"})
	off := r.insert(t, store.Paused, "goff", func(j *store.Job) { j.Kind = "torrent" })
	if err := r.m.SetFirstLast(bg, []string{on.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := r.m.SetFirstLast(bg, []string{off.ID}, false); err != nil {
		t.Fatal(err)
	}
	if len(r.e.setOpts) != 0 || eventDetail(t, r, on.ID, "first-last") != "" || eventDetail(t, r, off.ID, "first-last") != "" {
		t.Fatalf("an unchanged call sent %v or logged an event", r.e.setOpts)
	}
}

func TestFirstLastNotHeld(t *testing.T) {
	r := newRig(t)
	for _, st := range []store.State{store.Error, store.RetryWait} {
		j := r.torrentRow(t, st, nil)
		if err := r.m.SetFirstLast(bg, []string{j.ID}, true); err != nil {
			t.Fatal(err)
		}
		if len(r.e.setOpts) != 0 {
			t.Fatalf("%s: engine called %v", st, r.e.setOpts)
		}
		if got := r.get(t, j.ID).Options["bt-prioritize-piece"]; got != "head,tail" {
			t.Fatalf("%s: stored option %q", st, got)
		}
	}
}

func TestFirstLastRefused(t *testing.T) {
	r := newRig(t)
	seeding := r.torrentRow(t, store.Seeding, nil)
	done := r.torrentRow(t, store.Done, nil)
	http := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	for id, want := range map[string]string{seeding.ID: "has finished downloading", done.ID: "has finished downloading", http.ID: "not a torrent"} {
		err := r.m.SetFirstLast(bg, []string{id}, true)
		var bad *BadRequestError
		if !errors.As(err, &bad) || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want a bad request saying %q", err, want)
		}
	}
	if len(r.e.setOpts) != 0 {
		t.Fatalf("a refused call reached the engine: %v", r.e.setOpts)
	}
}

func TestAdoptAppliesTorrentOptions(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{
		URIs:    []string{"magnet:?xt=urn:btih:abc&dn=Linux"},
		Options: map[string]string{"bt-prioritize-piece": "head,tail", "seed-time": "30"},
	})
	parent := r.ref(t, j.ID)
	r.e.set("X", func(s *engine.EngineStatus) { s.State, s.IsBT = "active", true })
	r.e.set(parent, func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "X" })
	r.event(parent, engine.KindComplete)
	if len(r.e.setOpts) != 1 {
		t.Fatalf("SetOptions calls %v", r.e.setOpts)
	}
	got := r.e.setOpts[0]
	if got["seed-time"] != "30" || got["bt-prioritize-piece"] != "head,tail" || got["seed-ratio"] == "" {
		t.Fatalf("options applied to the followed download: %v", got)
	}
}

func TestActionsFirstLast(t *testing.T) {
	for _, kind := range []string{"torrent", "magnet", "http"} {
		for _, st := range []store.State{store.Queued, store.Active, store.Paused, store.RetryWait, store.Error, store.Seeding, store.Done, store.Removed} {
			want := kind != "http" && st != store.Seeding && st != store.Done && st != store.Removed
			if got := slices.Contains(Actions(&store.Job{State: st, Kind: kind}), ActFirstLast); got != want {
				t.Errorf("%s %s: first_last listed %v, want %v", kind, st, got, want)
			}
		}
	}
}

func TestAdoptTorrentLinkGetsDefaults(t *testing.T) {
	r := newRig(t)
	bt := &r.m.s.Load().BT
	bt.SeedMinutes, bt.SeedRatio, bt.FirstLastPieces = 30, 1.5, true
	j := r.add(t, AddParams{URIs: []string{"http://example.com/x.torrent"}})
	if _, has := j.Options["seed-time"]; has {
		t.Fatalf("an http job has seed options: %v", j.Options)
	}
	parent := r.ref(t, j.ID)
	r.e.set("X", func(s *engine.EngineStatus) { s.State, s.IsBT = "active", true })
	r.e.set(parent, func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "X" })
	r.event(parent, engine.KindComplete)
	want := map[string]string{"seed-time": "30", "seed-ratio": "1.5", "bt-prioritize-piece": "head,tail"}
	got := r.get(t, j.ID)
	for k, v := range want {
		if got.Options[k] != v {
			t.Errorf("row %s = %q, want %q", k, got.Options[k], v)
		}
	}
	if len(r.e.setOpts) != 1 || !maps.Equal(r.e.setOpts[0], want) {
		t.Fatalf("SetOptions calls %v, want %v", r.e.setOpts, want)
	}
}

func TestTorrentOptionsOnlyWhatRowHas(t *testing.T) {
	if o := torrentOptions(&store.Job{Options: map[string]string{"file-allocation": "none"}}); len(o) != 0 {
		t.Fatalf("got %v, want nothing", o)
	}
}
