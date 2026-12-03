package store

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func setPriority(t *testing.T, s *Store, j *Job, p int) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE jobs SET priority = ? WHERE id = ?`, p, j.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationSetsPriorityFromNum(t *testing.T) {
	p := filepath.Join(t.TempDir(), "l.db")
	s, err := openWith(p, migrations(t, 4))
	if err != nil {
		t.Fatal(err)
	}
	var js []*Job
	for _, n := range []string{"a", "b", "c"} {
		j := job(n, Queued)
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		js = append(js, j)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET priority = 0`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, j := range js {
		got, err := s.GetJob(ctx, j.ID)
		if err != nil || got.Priority != int(got.Num) || got.Num == 0 {
			t.Fatalf("job %s = prio %d num %d, %v", j.Name, got.Priority, got.Num, err)
		}
	}
	if v, _ := s.version(); v != 5 {
		t.Fatalf("version %d, want 5", v)
	}
}

func TestInsertGoesToBottom(t *testing.T) {
	s := open(t)
	a, b, c := job("a", Queued), job("b", Queued), job("c", Queued)
	for _, j := range []*Job{a, b} {
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	setPriority(t, s, b, 100)
	if err := s.InsertJob(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetJob(ctx, c.ID)
	if err != nil || c.Priority != 101 || got.Priority != 101 {
		t.Fatalf("c priority %d / %d, %v; want 101", c.Priority, got.Priority, err)
	}
}

func TestWaitingSortsByPriority(t *testing.T) {
	s := open(t)
	now := time.Now()
	a, b, c := job("a", Queued), job("b", Paused), job("c", RetryWait)
	act, bad := job("act", Active), job("bad", Error)
	d1, d2 := job("d1", Done), job("d2", Done)
	t1, t2 := now.Add(-time.Hour), now
	d1.FinishedAt, d2.FinishedAt = &t1, &t2
	for _, j := range []*Job{a, b, c, act, bad, d1, d2} {
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	setPriority(t, s, a, 3)
	setPriority(t, s, b, 1)
	setPriority(t, s, c, 2)
	js, err := s.ListJobs(ctx, Filter{IncludeHistory: true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, j := range js {
		names = append(names, j.Name)
	}
	if want := []string{"bad", "act", "b", "c", "a", "d2", "d1"}; !slices.Equal(names, want) {
		t.Fatalf("order %v, want %v", names, want)
	}
}

func TestPriorityRange(t *testing.T) {
	s := open(t)
	if lo, hi, err := s.PriorityRange(ctx); err != nil || lo != 0 || hi != 0 {
		t.Fatalf("empty: %d %d %v", lo, hi, err)
	}
	for _, p := range []int{-4, 2, 9} {
		j := job("j", Queued)
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		setPriority(t, s, j, p)
	}
	if lo, hi, err := s.PriorityRange(ctx); err != nil || lo != -4 || hi != 9 {
		t.Fatalf("range: %d %d %v", lo, hi, err)
	}
}
