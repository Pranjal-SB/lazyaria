package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/ytdlp"
)

const resolvedPage = "https://example.com/watch/1"

// repairRig has a resolved job and a resolver that answers with fixture.
// seen collects the arguments of every yt-dlp run; hook runs inside it.
func repairRig(t *testing.T, fixture string, count int) (r *rig, j *store.Job, seen *[][]string, hook *func()) {
	t.Helper()
	r = newRig(t)
	r.m.RuntimeDir = t.TempDir()
	fx, _ := filepath.Abs(filepath.Join("testdata", "ytdlp", fixture))
	seen, hook = new([][]string), new(func())
	r.m.video = videoHooks{
		detect: func(context.Context, config.Settings) ytdlp.Report {
			return ytdlp.Report{Path: "/fake/yt-dlp", Version: "2026.12.12"}
		},
		newResolver: func(bin, rt string) resolver {
			res := newResolver(bin, rt)
			res.run = func(_ context.Context, args ...string) ([]byte, []byte, error) {
				*seen = append(*seen, args)
				if *hook != nil {
					(*hook)()
				}
				b, err := os.ReadFile(fx)
				return b, nil, err
			}
			return res
		},
	}
	entry, _ := json.Marshal(resolverEntry{Page: resolvedPage, Selector: "-S res:1080", Kind: "yt-dlp", Version: "1", Count: count})
	j = r.insert(t, store.Active, "", func(j *store.Job) {
		j.URIs = []string{"https://old.example.com/clip.mp4?token=old"}
		j.Options = map[string]string{
			ResolverOption: string(entry),
			"header":       "Authorization: keep\nCookie: old=1\nUser-Agent: old",
			"cookies":      `[{"Name":"sid","Value":"abc","Domain":".example.com","Path":"/"}]`,
		}
	})
	ref := "gid1"
	j.EngineRef = &ref
	if _, err := r.st.UpdateJob(bg, j.ID, func(x *store.Job) error { x.EngineRef = &ref; return nil }); err != nil {
		t.Fatal(err)
	}
	r.e.set(engine.EngineRef(ref), func(s *engine.EngineStatus) {})
	return r, j, seen, hook
}

// expire fails the job with a 403 and waits for the repair to finish.
func (r *rig) expire(t *testing.T, j *store.Job) {
	t.Helper()
	ref := r.ref(t, j.ID)
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.ErrorCode, s.HTTPStatus = "error", 22, 403 })
	r.event(ref, engine.KindError)
	r.m.reresolving.Wait()
}

func TestExpiredVideoLinkIsRepaired(t *testing.T) {
	r, j, seen, _ := repairRig(t, "single.json", 0)
	r.expire(t, j)
	got := r.get(t, j.ID)
	if got.URIs[0] != "https://media.example.com/clip.mp4?token=abc" {
		t.Fatalf("link = %v", got.URIs)
	}
	h := got.Options["header"]
	for _, want := range []string{"Authorization: keep", "User-Agent: Mozilla/5.0", "Cookie: session=abc123"} {
		if !strings.Contains(h, want) {
			t.Errorf("header %q lacks %q", h, want)
		}
	}
	if strings.Contains(h, "old") {
		t.Errorf("header %q kept an old resolved value", h)
	}
	e, ok := entryOf(got)
	if !ok || e.Count != 1 || e.Page != resolvedPage || e.Selector != "-S res:1080" {
		t.Errorf("entry = %+v, ok %v", e, ok)
	}
	if got.Options["cookies"] == "" {
		t.Error("stored cookies were dropped")
	}
	if got.State == store.Error || !r.hasEvent(t, j.ID, "refreshed") {
		t.Errorf("state %s, refreshed event %v", got.State, r.hasEvent(t, j.ID, "refreshed"))
	}
	for _, o := range r.e.changeSet {
		if _, ok := o[ResolverOption]; ok {
			t.Error("the resolver entry reached the engine")
		}
	}
	// The stored cookies reached yt-dlp through a file that is gone now.
	args := (*seen)[0]
	i := 0
	for i < len(args) && args[i] != "--cookies" {
		i++
	}
	if i == len(args)-1 || i == len(args) {
		t.Fatalf("no --cookies in %v", args)
	}
	if _, err := os.Stat(filepath.Dir(args[i+1])); !os.IsNotExist(err) {
		t.Errorf("cookie folder survived: %v", err)
	}
	if m, _ := filepath.Glob(filepath.Join(r.m.RuntimeDir, cookieDirPrefix+"*")); len(m) != 0 {
		t.Errorf("left %v", m)
	}
}

func TestExpiredVideoLinkStopsAtThree(t *testing.T) {
	r, j, seen, _ := repairRig(t, "single.json", maxReResolves)
	r.expire(t, j)
	got := r.get(t, j.ID)
	if len(*seen) != 0 || got.State != store.Error || got.ErrorKind == nil || *got.ErrorKind != "link-expired" {
		t.Fatalf("runs %d, state %s, kind %v", len(*seen), got.State, got.ErrorKind)
	}
}

func TestExpiredPlainJobIsNotRepaired(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	ref := r.ref(t, j.ID)
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.ErrorCode, s.HTTPStatus = "error", 22, 403 })
	r.event(ref, engine.KindError)
	r.m.reresolving.Wait()
	if got := r.get(t, j.ID); got.State != store.Error || got.URIs[0] != "http://example.com/a.iso" {
		t.Fatalf("state %s uris %v", got.State, got.URIs)
	}
}

func TestExpiredLinkNowNeedingVideoModuleEndsJob(t *testing.T) {
	for _, f := range []string{"pair.json", "hls.json", "playlist.json"} {
		r, j, _, _ := repairRig(t, f, 0)
		r.expire(t, j)
		got := r.get(t, j.ID)
		if got.State != store.Error || got.ErrorMsg == nil || *got.ErrorMsg != videoModuleMessage {
			t.Errorf("%s: state %s msg %v", f, got.State, got.ErrorMsg)
		}
		if e, _ := entryOf(got); e.Count != 0 {
			t.Errorf("%s: count %d", f, e.Count)
		}
	}
}

func TestReResolveRunsOutsideTheManagerLock(t *testing.T) {
	r, j, _, hook := repairRig(t, "single.json", 0)
	entered, release := make(chan struct{}), make(chan struct{})
	*hook = func() { close(entered); <-release }
	ref := r.ref(t, j.ID)
	r.e.set(ref, func(s *engine.EngineStatus) { s.State, s.ErrorCode, s.HTTPStatus = "error", 22, 403 })
	r.event(ref, engine.KindError)
	<-entered
	done := make(chan error, 1)
	go func() { done <- r.m.Pause(bg, []string{j.ID}) }() // needs mu
	if err := <-done; err != nil {
		t.Error(err)
	}
	close(release)
	r.m.reresolving.Wait()
}

func TestReResolveWithoutEntryIsBadRequest(t *testing.T) {
	r := newRig(t)
	j := r.add(t, AddParams{URIs: []string{"http://example.com/a.iso"}})
	_, err := r.m.reResolve(bg, j.ID)
	if _, ok := errors.AsType[*BadRequestError](err); !ok {
		t.Fatalf("err = %v", err)
	}
}

func TestJobByResolverPage(t *testing.T) {
	r, j, _, _ := repairRig(t, "single.json", 0)
	if got, err := r.m.jobByResolverPage(bg, resolvedPage); err != nil || got != nil {
		t.Fatalf("active job matched: %v %v", got, err)
	}
	r.e.set(r.ref(t, j.ID), func(s *engine.EngineStatus) { s.State, s.ErrorCode, s.HTTPStatus = "error", 22, 403 })
	r.m.video.detect = func(context.Context, config.Settings) ytdlp.Report { return ytdlp.Report{} }
	r.event(r.ref(t, j.ID), engine.KindError)
	r.m.reresolving.Wait()
	got, err := r.m.jobByResolverPage(bg, resolvedPage)
	if err != nil || got == nil || got.ID != j.ID {
		t.Fatalf("got %v, %v", got, err)
	}
	if got, _ := r.m.jobByResolverPage(bg, resolvedPage+"x"); got != nil {
		t.Error("other page matched")
	}
	// The newest of two wins.
	r.clk.t = r.clk.t.Add(1e9)
	newer := r.insert(t, store.Paused, "", func(x *store.Job) {
		x.Options = map[string]string{ResolverOption: j.Options[ResolverOption]}
		x.CreatedAt = r.clk.now()
	})
	if got, _ := r.m.jobByResolverPage(bg, resolvedPage); got == nil || got.ID != newer.ID {
		t.Errorf("got %v, want %s", got, newer.ID)
	}
}

func TestResolveAddWithCookies(t *testing.T) {
	r, _, seen, _ := repairRig(t, "single.json", 0)
	cookies := []cookieRecord{{Name: "sid", Value: "abc", Domain: ".example.com", Path: "/"}}
	p, x, err := r.m.resolveAdd(bg, AddParams{URIs: []string{resolvedPage}, Video: true}, cookies)
	if err != nil {
		t.Fatal(err)
	}
	var back []cookieRecord
	if err := json.Unmarshal([]byte(x.cookies), &back); err != nil || len(back) != 1 || back[0] != cookies[0] {
		t.Fatalf("cookies %q: %v", x.cookies, err)
	}
	if p.Options["cookies"] != "" {
		t.Error("cookies in plain options")
	}
	if !strings.Contains(strings.Join((*seen)[0], " "), "--cookies") {
		t.Errorf("args %v", (*seen)[0])
	}
	if m, _ := filepath.Glob(filepath.Join(r.m.RuntimeDir, cookieDirPrefix+"*")); len(m) != 0 {
		t.Errorf("left %v", m)
	}
	j, err := r.m.add(bg, AddParams{URIs: p.URIs, Dir: r.dir, Options: p.Options}, x)
	if err != nil || j.Options["cookies"] == "" {
		t.Fatalf("stored %v, %v", j, err)
	}
}

func TestReResolveOneAtATimePerJob(t *testing.T) {
	r, j, _, hook := repairRig(t, "single.json", 0)
	var started sync.WaitGroup
	started.Add(1)
	release := make(chan struct{})
	var once sync.Once
	*hook = func() {
		once.Do(started.Done)
		<-release
	}
	errs := make(chan error, 2)
	go func() { _, err := r.m.reResolve(bg, j.ID); errs <- err }()
	started.Wait() // the first call holds the slot and is inside the resolver
	_, err := r.m.reResolve(bg, j.ID)
	if _, ok := errors.AsType[*BadRequestError](err); !ok || !strings.Contains(err.Error(), "already being fetched") {
		t.Fatalf("second call: err = %v", err)
	}
	close(release)
	if err := <-errs; err != nil {
		t.Fatalf("first call: %v", err)
	}
	if e, _ := entryOf(r.get(t, j.ID)); e.Count != 1 {
		t.Fatalf("count = %d, want 1", e.Count)
	}
	if _, err := r.m.reResolve(bg, j.ID); err != nil {
		t.Fatalf("third call: %v", err)
	}
	if e, _ := entryOf(r.get(t, j.ID)); e.Count != 2 {
		t.Fatalf("count = %d, want 2", e.Count)
	}
	r.m.fetchingMu.Lock()
	defer r.m.fetchingMu.Unlock()
	if len(r.m.fetching) != 0 {
		t.Errorf("in-flight set not empty: %v", r.m.fetching)
	}
}
