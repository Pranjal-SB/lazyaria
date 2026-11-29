package store

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func str(s string) *string { return &s }

func TestCaptureColumnsRoundTrip(t *testing.T) {
	s := open(t)
	j := job("a", Queued)
	j.CaptureToken, j.CaptureFrom = str("abc123"), str("chromium")
	if err := s.InsertJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetJob(ctx, j.ID)
	if err != nil || got.CaptureToken == nil || *got.CaptureToken != "abc123" || *got.CaptureFrom != "chromium" {
		t.Fatalf("got %+v, %v", got, err)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "abc123") || strings.Contains(string(b), "capture_token") || !strings.Contains(string(b), `"capture_from":"chromium"`) {
		t.Fatalf("json: %s", b)
	}
}

func TestCaptureTokenUnique(t *testing.T) {
	s := open(t)
	a, b := job("a", Queued), job("b", Queued)
	a.CaptureToken, b.CaptureToken = str("t"), str("t")
	if err := s.InsertJob(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertJob(ctx, b); err == nil {
		t.Fatal("a second job took the same token")
	}
}

func TestFilterCaptureTokens(t *testing.T) {
	s := open(t)
	for i, n := range []string{"a", "b", "c"} {
		j := job(n, Done)
		j.CaptureToken = str("tok" + n)
		if i == 2 {
			j.CaptureToken = nil
		}
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ListJobs(ctx, Filter{IncludeHistory: true, CaptureTokens: []string{"toka", "tokb", "tokc"}})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d jobs, %v", len(got), err)
	}
	got, _ = s.ListJobs(ctx, Filter{IncludeHistory: true, CaptureTokens: []string{"tokb"}})
	if len(got) != 1 || got[0].Name != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestFindByNameSize(t *testing.T) {
	s := open(t)
	old, cur := job("f.iso", Paused), job("f.iso", Error)
	old.TotalBytes, cur.TotalBytes = new(int64), new(int64)
	*old.TotalBytes, *cur.TotalBytes = 100, 100
	cur.CreatedAt = old.CreatedAt.Add(time.Second)
	zero := job("z.iso", Paused)
	zero.TotalBytes = new(int64)
	for _, j := range []*Job{old, cur, zero} {
		if err := s.InsertJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.FindByNameSize(ctx, "f.iso", 100, Paused, Error); err != nil || got.ID != cur.ID {
		t.Fatalf("got %v, %v; want the newest", got, err)
	}
	if _, err := s.FindByNameSize(ctx, "f.iso", 100, Done); err != ErrNotFound {
		t.Fatalf("state filter: %v", err)
	}
	if _, err := s.FindByNameSize(ctx, "f.iso", 99, Paused); err != ErrNotFound {
		t.Fatalf("size filter: %v", err)
	}
	if _, err := s.FindByNameSize(ctx, "z.iso", 0, Paused); err != ErrNotFound {
		t.Fatalf("size 0 matched: %v", err)
	}
}

func TestMigration0004FromV3(t *testing.T) {
	p := filepath.Join(t.TempDir(), "l.db")
	s, err := openWith(p, migrations(t, 3))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO jobs(id, kind, engine, state, name, uris, dir, created_at, num)
		VALUES('j1','http','aria2','queued','n','["http://x/n"]','/tmp',1,1)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.GetJob(ctx, "j1")
	if err != nil || got.CaptureToken != nil || got.CaptureFrom != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}
