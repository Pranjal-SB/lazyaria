package daemon

import (
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func wantOnlyPlain(t *testing.T, j *store.Job) {
	t.Helper()
	for _, k := range SecretOptions {
		if _, ok := j.Options[k]; ok {
			t.Errorf("row still has %s", k)
		}
	}
	if j.Options["split"] != "4" || j.Options["file-allocation"] != "none" {
		t.Errorf("plain options lost: %v", j.Options)
	}
}

func TestDoneScrubsSecretOptions(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}, Options: map[string]string{"header": "Cookie: s=1", "http-passwd": "p", "split": "4", "file-allocation": "none"}})
	r.st.UpdateJob(bg, j.ID, func(x *store.Job) error { x.Staged = false; return nil }) // a row from before staging
	ref := r.ref(t, j.ID)
	r.e.setState(ref, "complete")
	r.event(ref, engine.KindComplete)
	got := r.get(t, j.ID)
	if got.State != store.Done {
		t.Fatalf("state %s", got.State)
	}
	wantOnlyPlain(t, got)
}

func TestPublishScrubsSecretOptions(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}, Options: map[string]string{"header": "Cookie: s=1", "http-passwd": "p", "split": "4", "file-allocation": "none"}})
	stageFiles(t, j, map[string]string{"a.iso": "x"})
	got := r.complete(t, j, "a.iso")
	if got.State != store.Done {
		t.Fatalf("state %s", got.State)
	}
	wantOnlyPlain(t, got)
}

func TestRemovedKeepsSecretsForUndo(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}, Options: map[string]string{"header": "Cookie: s=1"}})
	tok, _, err := r.m.Remove(bg, []string{j.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	r.m.purge(bg)
	if r.get(t, j.ID).Options["header"] == "" {
		t.Fatal("scrubbed inside the undo window")
	}
	if err := r.m.Undo(bg, tok); err != nil {
		t.Fatal(err)
	}
	if err := r.resume([]string{j.ID}); err != nil {
		t.Fatal(err)
	}
	last := r.e.adds[len(r.e.adds)-1]
	if last.Options["header"] != "Cookie: s=1" {
		t.Fatalf("resume lost the cookie: %v", last.Options)
	}
}

func TestPurgeScrubsRemovedAfterUndo(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}, Options: map[string]string{"header": "Cookie: s=1", "split": "4"}})
	if _, _, err := r.m.Remove(bg, []string{j.ID}, false); err != nil {
		t.Fatal(err)
	}
	r.clk.add(11 * time.Second)
	r.m.purge(bg)
	got := r.get(t, j.ID)
	if got.State != store.Removed {
		t.Fatalf("state %s", got.State)
	}
	if _, ok := got.Options["header"]; ok || got.Options["split"] != "4" {
		t.Fatalf("options %v", got.Options)
	}
}
