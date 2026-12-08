package daemon

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		code, http int
		msg        string
		done       int64
		detailHTTP int
		state      store.State
		kind       string
	}{
		{"429", 22, 429, "", 0, 0, store.RetryWait, "rate-limited"},
		{"403", 22, 403, "", 0, 0, store.Error, "link-expired"},
		{"410", 22, 410, "", 0, 0, store.Error, "link-expired"},
		{"500", 22, 500, "", 0, 0, store.Error, "http-500"},
		{"not found", 3, 0, "", 0, 0, store.Error, "not-found"},
		{"auth", 24, 0, "", 0, 0, store.Error, "auth"},
		{"busy", 29, 0, "", 0, 0, store.Error, "server-busy"},
		{"exists", 13, 0, "", 0, 0, store.Error, "exists"},
		{"timeout", 2, 0, "", 0, 0, store.Error, "network"},
		{"network", 6, 0, "", 0, 0, store.Error, "network"},
		{"dns", 19, 0, "", 0, 0, store.Error, "network"},
		{"unfinished", 7, 0, "", 0, 0, store.Active, ""},
		{"other", 32, 0, "", 0, 0, store.Error, "aria2-32"},
		{"refused on fresh add", 1, 0, "No URI available.", 0, 0, store.Error, "network"},
		{"hidden status after resume", 1, 0, "No URI available.", 500, 0, store.Error, "http-unknown"},
		{"hidden 22", 22, 0, "", 500, 0, store.Error, "http-unknown"},
		{"status from details", 22, 0, "", 500, 403, store.Error, "link-expired"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
			ref := r.ref(t, j.ID)
			r.e.set(ref, func(s *engine.EngineStatus) { s.State = "active" })
			r.event(ref, engine.KindStart)
			r.e.set(ref, func(s *engine.EngineStatus) {
				s.State, s.ErrorCode, s.HTTPStatus, s.ErrorMsg, s.Done = "error", c.code, c.http, c.msg, c.done
			})
			if c.detailHTTP != 0 {
				r.e.details[ref] = engine.EngineDetails{Status: engine.EngineStatus{HTTPStatus: c.detailHTTP}}
			}
			r.event(ref, engine.KindError)
			got := r.get(t, j.ID)
			if got.State != c.state {
				t.Fatalf("state %s, want %s", got.State, c.state)
			}
			if c.kind != "" && (got.ErrorKind == nil || *got.ErrorKind != c.kind) {
				t.Fatalf("kind %v, want %s", got.ErrorKind, c.kind)
			}
			if c.state == store.RetryWait {
				want := r.clk.now().Add(30 * time.Second)
				if got.RetryAt == nil || got.RetryAt.Sub(want).Abs() > time.Millisecond {
					t.Fatalf("retry_at %v, want %v", got.RetryAt, want)
				}
			}
		})
	}
}

func TestNetworkAutoRetry(t *testing.T) {
	r := newRig(t)
	r.m.s.Load().Retry.AutoRetry = []string{"429", "network"}
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	ref := r.ref(t, j.ID)
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.ErrorCode, s.ErrorMsg = "error", 1, "No URI available." })
	r.event(ref, engine.KindError)
	if got := r.get(t, j.ID); got.State != store.RetryWait {
		t.Fatalf("state %s, want retry-wait", got.State)
	}
}

func TestDiskFullPausesSameDir(t *testing.T) {
	r := newRig(t)
	a := r.add(t, AddParams{URIs: []string{"http://example.com/a"}})
	b := r.add(t, AddParams{URIs: []string{"http://example.com/b"}})
	other := r.add(t, AddParams{URIs: []string{"http://example.com/c"}, Dir: t.TempDir()})
	for _, j := range []*store.Job{a, b, other} {
		ref := r.ref(t, j.ID)
		r.e.setState(ref, "active")
		r.event(ref, engine.KindStart)
	}
	sub := r.bus.Subscribe(false)
	defer sub.Close()
	ra := r.ref(t, a.ID)
	r.e.set(ra, func(s *engine.EngineStatus) { s.State, s.ErrorCode = "error", 9 })
	r.event(ra, engine.KindError)
	if got := r.get(t, a.ID); got.State != store.Error || *got.ErrorKind != "disk-full" {
		t.Fatalf("a: %s %v", got.State, got.ErrorKind)
	}
	if got := r.get(t, b.ID); got.State != store.Paused {
		t.Fatalf("b in same dir: %s, want paused", got.State)
	}
	if got := r.get(t, other.ID); got.State != store.Active {
		t.Fatalf("other dir: %s, want active", got.State)
	}
	// The banner names the jobs it paused, so a client never takes a
	// user's own pause in that folder for this one.
	for {
		ev := <-sub.Events()
		if ev.Type == "banner" {
			if jobs, _ := ev.Data["jobs"].([]string); len(jobs) != 1 || jobs[0] != b.ID {
				t.Fatalf("disk_full banner jobs = %v, want [%s]", ev.Data["jobs"], b.ID)
			}
			break
		}
	}
}

func TestSeedingState(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{Torrent: []byte("d4:infod4:name1:xee")})
	if r.e.adds[0].Options["seed-time"] != "0" {
		t.Fatalf("seed-time %q, want 0", r.e.adds[0].Options["seed-time"])
	}
	stageFiles(t, j, map[string]string{"x": "x"}) // torrents finish in staging
	ref := r.ref(t, j.ID)
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.IsBT = "active", true })
	r.event(ref, engine.KindStart)
	r.event(ref, engine.KindBTComplete)
	if got := r.get(t, j.ID); got.State != store.Seeding {
		t.Fatalf("after bt-complete: %s", got.State)
	}
	r.e.setState(ref, "complete")
	r.event(ref, engine.KindComplete)
	got := r.get(t, j.ID)
	if got.State != store.Done || got.FinishedAt == nil {
		t.Fatalf("after complete: %s", got.State)
	}
}

func TestSeederStatusMeansSeeding(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{Torrent: []byte("d4:infod4:name1:xee")})
	stageFiles(t, j, map[string]string{"x": "x"}) // torrents finish in staging
	ref := r.ref(t, j.ID)
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.Seeder = "active", true })
	r.event(ref, engine.KindStart) // the bt-complete notification was missed
	if got := r.get(t, j.ID); got.State != store.Seeding {
		t.Fatalf("state %s, want seeding", got.State)
	}
}

func TestAutoRenameTracked(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/file.zip"}, Out: "file.zip"})
	ref := r.ref(t, j.ID)
	wfile(t, filepath.Join(stagingDir(j), "file.1.zip"), "zip")
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.Path = "complete", stagingDir(j)+"/file.1.zip" })
	r.event(ref, engine.KindComplete)
	got := r.get(t, j.ID)
	// The job keeps its own name, and the file is published under it.
	if got.Out == nil || *got.Out != "file.zip" || got.Name != "file.zip" || read(t, filepath.Join(r.dir, "file.zip")) != "zip" {
		t.Fatalf("out %v name %q", got.Out, got.Name)
	}
	if got.State != store.Done {
		t.Fatalf("state %s", got.State)
	}
	if !r.hasEvent(t, j.ID, "renamed") {
		t.Fatal("no renamed event")
	}
}

func TestMagnetAdoption(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"magnet:?xt=urn:btih:abc&dn=Linux"}})
	if j.Kind != "magnet" || j.Name != "Linux" {
		t.Fatalf("kind %q name %q", j.Kind, j.Name)
	}
	parent := r.ref(t, j.ID)
	r.e.set("X", func(s *engine.EngineStatus) { s.State, s.IsBT = "active", true })
	r.e.set(parent, func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "X" })
	r.event(parent, engine.KindComplete)
	got := r.get(t, j.ID)
	if *got.EngineRef != "X" || got.State == store.Done {
		t.Fatalf("ref %s state %s", *got.EngineRef, got.State)
	}
	if got.Dir != r.dir {
		t.Fatalf("dir changed: %s", got.Dir)
	}
	if len(r.e.removed) != 1 || r.e.removed[0] != parent {
		t.Fatalf("parent not removed: %v", r.e.removed)
	}
}

// An HTTP link to a .torrent becomes a torrent job: Out, the name and the
// byte counts of the .torrent file are dropped, and the torrent's name is
// learned, so remove and the origin stamp reach the payload.
func TestHTTPTorrentAdoption(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/x.torrent"}})
	parent := r.ref(t, j.ID)
	r.e.set(parent, func(s *engine.EngineStatus) {
		s.State, s.Path, s.Total, s.Done = "active", filepath.Join(stagingDir(j), "x.torrent"), 900, 900
	})
	r.event(parent, engine.KindStart)
	r.e.set("X", func(s *engine.EngineStatus) { s.State, s.IsBT, s.Name = "active", true, "Music" })
	r.e.set(parent, func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "X" })
	r.event(parent, engine.KindComplete)
	got := r.get(t, j.ID)
	if *got.EngineRef != "X" || got.Kind != "torrent" || got.Out != nil || got.TotalBytes != nil || got.DoneBytes != nil {
		t.Fatalf("ref %s kind %q out %v total %v done %v; want a torrent job with no file of its own yet",
			*got.EngineRef, got.Kind, got.Out, got.TotalBytes, got.DoneBytes)
	}
	r.event("X", engine.KindStart)
	if got := r.get(t, j.ID); got.Name != "Music" {
		t.Fatalf("name %q, want the torrent's", got.Name)
	}

	// The job is kind torrent now, but a re-add after an engine restart
	// fetches the .torrent again; the second adoption must drop it too.
	if err := r.e.Remove(bg, "X"); err != nil {
		t.Fatal(err)
	}
	if err := r.m.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	again := r.ref(t, j.ID)
	r.e.set(again, func(s *engine.EngineStatus) {
		s.State, s.Path, s.Total, s.Done = "active", filepath.Join(stagingDir(j), "x.torrent"), 900, 900
	})
	r.event(again, engine.KindStart)
	r.e.set("Y", func(s *engine.EngineStatus) { s.State, s.IsBT, s.Name = "active", true, "Music" })
	r.e.set(again, func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "Y" })
	r.event(again, engine.KindComplete)
	got = r.get(t, j.ID)
	if *got.EngineRef != "Y" || got.Kind != "torrent" || got.Name != "download" || got.Out != nil || got.TotalBytes != nil || got.DoneBytes != nil {
		t.Fatalf("second adoption: ref %s kind %q name %q out %v total %v done %v; want the .torrent file dropped again",
			*got.EngineRef, got.Kind, got.Name, got.Out, got.TotalBytes, got.DoneBytes)
	}
}

func TestExistsHints(t *testing.T) {
	for _, c := range []struct {
		code      int
		want, not string
	}{
		{13, "Move or rename the existing file", "Another download"},
		{11, "Another download in aria2 is writing the same file", "Move or rename"},
	} {
		var x store.Job
		setErr(&x, "exists", engine.EngineStatus{ErrorCode: c.code, ErrorMsg: "File /d/a.bin exists."})
		if msg := *x.ErrorMsg; !strings.Contains(msg, c.want) || strings.Contains(msg, c.not) {
			t.Errorf("code %d: %q", c.code, msg)
		}
	}
}

// A retry that fails before any reply reports 0 bytes; the job keeps the
// count. A new file resets it.
func TestDoneBytesKept(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.bin"}, Out: "a.bin"})
	path := filepath.Join(stagingDir(j), "a.bin")
	j = r.m.apply(bg, j, engine.EngineStatus{State: "active", Done: 100, Total: 1000, Path: path}, "")
	if j.DoneBytes == nil || *j.DoneBytes != 100 {
		t.Fatalf("done %v after writing", j.DoneBytes)
	}
	j = r.m.apply(bg, j, engine.EngineStatus{State: "error", ErrorCode: 22, HTTPStatus: 503, Path: path}, "")
	if got := r.get(t, j.ID); got.DoneBytes == nil || *got.DoneBytes != 100 {
		t.Fatalf("after a failed retry done %v, want 100", got.DoneBytes)
	}
	j = r.get(t, j.ID)
	j.State = store.Active
	j = r.m.trackName(bg, j, engine.EngineStatus{Path: filepath.Join(stagingDir(j), "a.1.bin")})
	if *j.DoneBytes != 0 || *j.Out != "a.1.bin" {
		t.Fatalf("after a rename out %q done %v", *j.Out, *j.DoneBytes)
	}
}

// A link job that was running when its .torrent completes leaves the
// followed download paused; the scheduler started the link, so it starts
// the payload too.
func TestAdoptReleasesHeldChild(t *testing.T) {
	for _, c := range []struct {
		name string
		row  store.State
	}{{"active", store.Active}, {"released", store.Queued}} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			j := r.insert(t, c.row, "p1", func(x *store.Job) { x.URIs = []string{"http://x/a.torrent"} })
			if c.row == store.Active {
				r.e.setState("p1", "active")
			} else {
				r.e.setState("p1", "paused")
				r.m.released[j.ID] = true
			}
			r.e.set("X", func(s *engine.EngineStatus) { s.State, s.IsBT = "paused", true })
			r.e.set("p1", func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "X" })
			r.event("p1", engine.KindComplete)
			got := r.get(t, j.ID)
			if got.EngineRef == nil || *got.EngineRef != "X" {
				t.Fatalf("ref %v, want X", got.EngineRef)
			}
			if len(r.e.resumed) != 1 || r.e.resumed[0] != "X" {
				t.Fatalf("resumed %v, want [X]", r.e.resumed)
			}
		})
	}
}

// A job the user paused stays paused when its .torrent completes.
func TestAdoptKeepsPausedJobChild(t *testing.T) {
	r := newRig(t)
	j := r.insert(t, store.Paused, "p1", func(x *store.Job) { x.URIs = []string{"http://x/a.torrent"} })
	r.e.set("X", func(s *engine.EngineStatus) { s.State, s.IsBT = "paused", true })
	r.e.set("p1", func(s *engine.EngineStatus) { s.State, s.FollowedBy = "complete", "X" })
	r.event("p1", engine.KindComplete)
	got := r.get(t, j.ID)
	if got.EngineRef == nil || *got.EngineRef != "X" {
		t.Fatalf("ref %v, want X", got.EngineRef)
	}
	if got.State != store.Paused {
		t.Fatalf("state %s, want paused", got.State)
	}
	if len(r.e.resumed) != 0 {
		t.Fatalf("resumed %v, want nothing", r.e.resumed)
	}
}
