package daemon

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// pausedISO is a paused f.iso of 100 bytes, as a stalled capture leaves it.
func pausedISO(t *testing.T, r *rig) *store.Job {
	t.Helper()
	j := r.add(t, AddParams{URIs: []string{"https://dl.example.com/f.iso?sig=old"}, Out: "f.iso", Total: 100,
		StartPaused: true, Options: map[string]string{"header": "Cookie: old=1", "referer": "https://old.example/"}})
	from, tok := "chromium", "0123456789abcdef0123456789abcdef"
	j, err := r.m.change(bg, j.ID, "x", "", func(x *store.Job) { x.CaptureFrom, x.CaptureToken = &from, &tok })
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func newCap(cookie string) CaptureParams {
	p := cap1()
	p.URL, p.Cookie = "https://dl.example.com/f.iso?sig=new", cookie
	return p
}

func TestCaptureRefreshPausedJob(t *testing.T) {
	r := captureRig(t)
	old := pausedISO(t, r)
	res, err := r.m.Capture(bg, newCap("new=2"))
	if err != nil || res.Outcome != OutcomeRefreshed || res.Item.Token != "" || res.Item.Num != old.Num {
		t.Fatalf("%+v %v", res, err)
	}
	got := r.get(t, old.ID)
	if got.URIs[0] != "https://dl.example.com/f.iso?sig=new" {
		t.Fatalf("uri %v", got.URIs)
	}
	if js, _ := r.st.ListJobs(bg, store.Filter{}); len(js) != 1 {
		t.Fatalf("%d rows", len(js))
	}
	if !r.hasEvent(t, old.ID, "refreshed") {
		t.Fatal("no refreshed event")
	}
}

func TestCaptureRefreshReplacesHeaders(t *testing.T) {
	r := captureRig(t)
	old := pausedISO(t, r)
	if _, err := r.m.Capture(bg, newCap("new=2")); err != nil {
		t.Fatal(err)
	}
	got := r.get(t, old.ID)
	if got.Options["header"] != "Cookie: new=2" || got.Options["referer"] != "https://example.com/" ||
		got.Options["user-agent"] != "Mozilla/5.0" || *got.Referrer != "https://example.com/" {
		t.Fatalf("row options %v", got.Options)
	}
	set := r.e.changeSet[len(r.e.changeSet)-1]
	if set["header"] != "Cookie: new=2" {
		t.Fatalf("engine set %v", set)
	}
	if b := fmt.Sprint(got.Options, set); strings.Contains(b, "old=1") {
		t.Fatalf("the stale cookie survived: %s", b)
	}
	// No cookie in the new click: the old one goes.
	p := newCap("")
	if _, err := r.m.Capture(bg, p); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.get(t, old.ID).Options["header"]; ok {
		t.Fatal("an empty cookie kept the old header")
	}
	if set := r.e.changeSet[len(r.e.changeSet)-1]; set["header"] != "" {
		t.Fatalf("engine set %v, want the header deleted", set)
	}
}

func TestCaptureRefreshNeedsKnownSize(t *testing.T) {
	r := captureRig(t)
	pausedISO(t, r)
	p := newCap("new=2")
	p.Size = 0
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Outcome == OutcomeRefreshed {
		t.Fatalf("%+v %v", res, err)
	}
	if js, _ := r.st.ListJobs(bg, store.Filter{}); len(js) != 2 {
		t.Fatalf("%d rows, want a second job", len(js))
	}
	p.Size = 99 // another size is another file
	if res, _ := r.m.Capture(bg, p); res.Outcome == OutcomeRefreshed {
		t.Fatal("refreshed a job of another size")
	}
}

func TestCaptureRefreshSkipsDone(t *testing.T) {
	r := captureRig(t)
	r.insert(t, store.Done, "", func(x *store.Job) { x.Name, x.TotalBytes = "f.iso", new(int64); *x.TotalBytes = 100 })
	res, err := r.m.Capture(bg, newCap("new=2"))
	if err != nil || res.Outcome != OutcomeDuplicate || res.Item.Token != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if len(r.e.changeSet) != 0 {
		t.Fatal("a done job was refreshed")
	}
}

func activeISO(t *testing.T, r *rig) *store.Job {
	j := r.add(t, AddParams{URIs: []string{"https://dl.example.com/f.iso?sig=old"}, Out: "f.iso", Total: 100})
	ref := r.ref(t, j.ID)
	r.e.setState(ref, "active")
	r.event(ref, engine.KindStart)
	return j
}

func TestCaptureDuplicateActive(t *testing.T) {
	r := captureRig(t)
	activeISO(t, r)
	p := newCap("new=2")
	p.URL = "https://other.example.com/f.iso" // not the same link
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Outcome != OutcomeDuplicate || res.Item.Token != "" {
		t.Fatalf("%+v %v", res, err)
	}
	p.Again = true
	res, err = r.m.Capture(bg, p)
	if err != nil || res.Outcome != OutcomeStarted {
		t.Fatalf("again: %+v %v", res, err)
	}
}

func TestCaptureDuplicateURL(t *testing.T) {
	r := captureRig(t)
	r.add(t, AddParams{URIs: []string{"https://dl.example.com/x.iso"}})
	p := newCap("")
	p.URL, p.NameHint, p.Size = "https://dl.example.com/x.iso", "", 0
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Outcome != OutcomeDuplicate {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestCaptureDuplicatesAllow(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Reliability.Duplicates = "allow"
	activeISO(t, r)
	res, err := r.m.Capture(bg, newCap("new=2"))
	if err != nil || res.Outcome != OutcomeStarted {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestCaptureConcurrentSameFile(t *testing.T) {
	r := captureRig(t)
	var wg sync.WaitGroup
	outs := make([]string, 8)
	for i := range outs {
		wg.Go(func() {
			res, err := r.m.Capture(bg, newCap(fmt.Sprint("c=", i)))
			if err != nil {
				t.Error(err)
			}
			outs[i] = res.Outcome
		})
	}
	wg.Wait()
	started, dup := 0, 0
	for _, o := range outs {
		switch o {
		case OutcomeStarted:
			started++
		case OutcomeDuplicate:
			dup++
		}
	}
	if js, _ := r.st.ListJobs(bg, store.Filter{}); started != 1 || dup != len(outs)-1 || len(js) != 1 {
		t.Fatalf("started %d, duplicate %d, rows %d", started, dup, len(js))
	}
}

func TestCaptureRefreshSkipsUserJob(t *testing.T) {
	r := captureRig(t)
	old := r.add(t, AddParams{URIs: []string{"https://alice:hunter2@intranet.example/f.iso"}, Out: "f.iso", Total: 100, StartPaused: true})
	before := r.get(t, old.ID)
	p := cap1()
	p.URL, p.Cookie = "https://evil.example/f.iso", ""
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Outcome == OutcomeRefreshed {
		t.Fatalf("%+v %v", res, err)
	}
	got := r.get(t, old.ID)
	if fmt.Sprint(got.URIs, got.Options) != fmt.Sprint(before.URIs, before.Options) || len(r.e.changeSet) != 0 {
		t.Fatalf("the user's job changed: %v %v", got.URIs, got.Options)
	}
}

func TestCaptureRefreshNeedsSameSite(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Capture.Confirm = "ask"
	first, err := r.m.Capture(bg, cap1()) // paused, from a capture
	if err != nil {
		t.Fatal(err)
	}
	p := cap1()
	p.URL, p.Referer = "https://evil.example/f.iso", "https://evil.example/page"
	if res, _ := r.m.Capture(bg, p); res.Outcome == OutcomeRefreshed {
		t.Fatal("refreshed a job from another site")
	}
	// Same page (referer host), another CDN host: refreshed, no basic auth left.
	j, _ := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{first.Item.Token}})
	r.m.change(bg, j[0].ID, "x", "", func(x *store.Job) { x.Options["http-user"], x.Options["http-passwd"] = "u", "p" })
	p = cap1()
	p.URL = "https://cdn.other.example/f.iso?sig=2"
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Outcome != OutcomeRefreshed {
		t.Fatalf("%+v %v", res, err)
	}
	got := r.get(t, j[0].ID)
	for _, k := range []string{"http-user", "http-passwd", "ftp-user", "ftp-passwd"} {
		if _, ok := got.Options[k]; ok {
			t.Fatalf("%s kept: %v", k, got.Options)
		}
	}
	if set := r.e.changeSet[len(r.e.changeSet)-1]; set["http-passwd"] != "" {
		t.Fatalf("engine set %v", set)
	}
}

func TestCaptureMagnetSkipsRefresh(t *testing.T) {
	r := captureRig(t)
	pausedISO(t, r)
	p := newCap("")
	p.Referer = "https://dl.example.com/page"
	p.URL = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=f.iso"
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Outcome == OutcomeRefreshed {
		t.Fatalf("%+v %v", res, err)
	}
}
