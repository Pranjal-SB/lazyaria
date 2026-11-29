package store

import (
	"testing"
	"time"
)

func TestScrubSecretsLeavesActive(t *testing.T) {
	s := open(t)
	act, done, rm := job("a", Active), job("d", Done), job("r", Removed)
	old := time.Now().Add(-time.Hour)
	rm.RemovedAt = &old
	for _, j := range []*Job{act, done, rm} {
		j.Options = map[string]string{"header": "Cookie: s=1", "http-passwd": "p", "split": "4"}
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.ScrubSecrets(ctx, []string{"header", "http-passwd"}, time.Now())
	if err != nil || n != 2 {
		t.Fatalf("changed %d, %v", n, err)
	}
	for id, want := range map[string]bool{act.ID: true, done.ID: false, rm.ID: false} {
		j, _ := s.GetJob(ctx, id)
		if _, has := j.Options["header"]; has != want {
			t.Errorf("%s: header present = %v", j.Name, has)
		}
		if j.Options["split"] != "4" {
			t.Errorf("%s lost split", j.Name)
		}
	}
	if n, _ := s.ScrubSecrets(ctx, []string{"header"}, time.Now()); n != 0 {
		t.Fatalf("second pass changed %d", n)
	}
}

func TestSecureDeleteOn(t *testing.T) {
	s := open(t)
	var v int
	if err := s.db.QueryRow(`PRAGMA secure_delete`).Scan(&v); err != nil || v != 1 {
		t.Fatalf("secure_delete = %d, %v", v, err)
	}
}
