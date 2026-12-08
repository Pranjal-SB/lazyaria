package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/trash"
)

func captureRig(t *testing.T) *rig {
	r := newRig(t)
	r.m.s.Load().Downloads.Dir = r.dir
	return r
}

func cap1() CaptureParams {
	return CaptureParams{URL: "https://dl.example.com/f.iso?sig=x", Referer: "https://example.com/", UserAgent: "Mozilla/5.0",
		Cookie: "sid=1", NameHint: "f.iso", Size: 100, Browser: "chromium"}
}

func TestCaptureStarts(t *testing.T) {
	r := captureRig(t)
	res, err := r.m.Capture(bg, cap1())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeStarted || len(res.Item.Token) != 32 || strings.Trim(res.Item.Token, "0123456789abcdef") != "" {
		t.Fatalf("result %+v", res)
	}
	j, err := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
	if err != nil || len(j) != 1 {
		t.Fatalf("lookup by token: %v %v", j, err)
	}
	row := j[0]
	if *row.CaptureFrom != "chromium" || row.Options["header"] != "Cookie: sid=1" ||
		row.Options["referer"] != "https://example.com/" || row.Options["user-agent"] != "Mozilla/5.0" ||
		row.Out == nil || *row.Out != "f.iso" || *row.Referrer != "https://example.com/" || *row.TotalBytes != 100 {
		t.Fatalf("row %+v", row)
	}
	if res.Item.Num != row.Num || res.Item.Total != 100 {
		t.Fatalf("item %+v", res.Item)
	}
	if !r.hasEvent(t, row.ID, "captured") {
		t.Fatal("no captured event")
	}
	evs, _ := r.st.Events(bg, row.ID)
	for _, e := range evs {
		if e.Kind == "captured" && e.Detail != "from chromium" {
			t.Fatalf("detail %q", e.Detail)
		}
	}
}

func TestCaptureAskMode(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Capture.Confirm = "ask"
	res, err := r.m.Capture(bg, cap1())
	if err != nil || res.Outcome != OutcomeAsked || res.Item.State != store.Paused {
		t.Fatalf("%+v %v", res, err)
	}
	if res.Item.Label != "waiting for you (from browser)" {
		t.Fatalf("label %q", res.Item.Label)
	}
}

func TestCaptureStartPausedSettingAsks(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Downloads.StartPaused = true
	res, err := r.m.Capture(bg, cap1())
	if err != nil || res.Outcome != OutcomeAsked {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestCaptureEventRecorded(t *testing.T) {
	r := captureRig(t)
	res, _ := r.m.Capture(bg, cap1())
	js, _ := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
	if !r.hasEvent(t, js[0].ID, "captured") {
		t.Fatal("no captured event")
	}
}

func TestCaptureOnExistsAskRenames(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Reliability.Duplicates = "allow"
	r.m.s.Load().Downloads.OnExists = "ask"
	os.WriteFile(filepath.Join(r.dir, "f.iso"), []byte("mine"), 0o600)
	if _, err := r.m.Capture(bg, cap1()); err != nil {
		t.Fatalf("capture with a file in the way: %v", err)
	}
	if _, err := r.m.Add(bg, AddParams{URIs: []string{"http://example.com/f.iso"}, Dir: r.dir}); err == nil {
		t.Fatal("a plain add must still ask")
	}
}

func TestCaptureRejectsControlChars(t *testing.T) {
	r := captureRig(t)
	for field, set := range map[string]func(*CaptureParams, string){
		"referer":    func(p *CaptureParams, v string) { p.Referer = "https://a/" + v },
		"user_agent": func(p *CaptureParams, v string) { p.UserAgent = v },
		"cookie":     func(p *CaptureParams, v string) { p.Cookie = v },
		"name_hint":  func(p *CaptureParams, v string) { p.NameHint = v },
	} {
		for _, bad := range []string{"a\r\nX-Evil: 1", "a\x00b", "a\x7f"} {
			p := cap1()
			set(&p, bad)
			_, err := r.m.Capture(bg, p)
			var br *BadRequestError
			if !errors.As(err, &br) || !strings.Contains(err.Error(), field) {
				t.Errorf("%s %q: err = %v", field, bad, err)
			}
		}
	}
	if len(r.e.adds) != 0 {
		t.Fatal("a refused capture reached the engine")
	}
}

func TestCaptureRejectsScheme(t *testing.T) {
	r := captureRig(t)
	for _, u := range []string{"file:///etc/passwd", "javascript:x", "data:,x", "https:///nohost", ""} {
		p := cap1()
		p.URL = u
		if _, err := r.m.Capture(bg, p); err == nil {
			t.Errorf("accepted %q", u)
		}
	}
	p := cap1()
	p.URL = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"
	res, err := r.m.Capture(bg, p)
	if err != nil {
		t.Fatalf("magnet: %v", err)
	}
	js, _ := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
	if _, ok := js[0].Options["header"]; ok || js[0].Out != nil {
		t.Fatalf("magnet kept the cookie or hint: %+v", js[0])
	}
}

func TestCaptureFieldCaps(t *testing.T) {
	r := captureRig(t)
	for name, mod := range map[string]func(*CaptureParams){
		"cookie":  func(p *CaptureParams) { p.Cookie = strings.Repeat("a", 16<<10+1) },
		"url":     func(p *CaptureParams) { p.URL = "https://h/" + strings.Repeat("a", 8<<10) },
		"ua":      func(p *CaptureParams) { p.UserAgent = strings.Repeat("a", 513) },
		"browser": func(p *CaptureParams) { p.Browser = "Chromium!" },
		"hint":    func(p *CaptureParams) { p.NameHint = strings.Repeat("a", 1025) },
		"size":    func(p *CaptureParams) { p.Size = 1<<50 + 1 },
	} {
		p := cap1()
		mod(&p)
		if _, err := r.m.Capture(bg, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	p := cap1()
	p.Cookie = strings.Repeat("a", 16<<10)
	p.Size = -1
	res, err := r.m.Capture(bg, p)
	if err != nil || res.Item.Total != 0 {
		t.Fatalf("size -1: %+v %v", res, err)
	}
}

func TestCaptureNameHintTraversal(t *testing.T) {
	r := captureRig(t)
	for _, h := range []string{"../../.bashrc", "/etc/passwd", "..", "a/b/../../../c"} {
		p := cap1()
		p.NameHint, p.URL = h, "https://h/"+filepath.Base(h)+"?x"
		res, err := r.m.Capture(bg, p)
		if err != nil {
			t.Fatalf("%q: %v", h, err)
		}
		js, _ := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
		out := ""
		if js[0].Out != nil {
			out = *js[0].Out
		}
		if (out != "" && !filepath.IsLocal(out)) || strings.Contains(out, "/") || !filepath.IsLocal(js[0].Name) {
			t.Errorf("%q -> out %q name %q", h, out, js[0].Name)
		}
	}
}

func captured(t *testing.T, r *rig) CaptureItem {
	t.Helper()
	res, err := r.m.Capture(bg, cap1())
	if err != nil {
		t.Fatal(err)
	}
	return res.Item
}

func tokenJob(t *testing.T, r *rig, tok string) *store.Job {
	t.Helper()
	js, err := r.st.ListJobs(bg, store.Filter{IncludeHistory: true, CaptureTokens: []string{tok}})
	if err != nil || len(js) != 1 {
		t.Fatalf("%v %v", js, err)
	}
	return js[0]
}

func TestCaptureStartQueues(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Capture.Confirm = "ask"
	it := captured(t, r)
	got, err := r.m.CaptureStart(bg, it.Token)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != store.Queued || strings.Contains(got.Label, "waiting for you") || got.Token != it.Token {
		t.Fatalf("%+v", got)
	}
	if len(r.e.resumed) != 0 {
		t.Fatalf("CaptureStart resumed in the engine: %v", r.e.resumed)
	}
	if row := tokenJob(t, r, it.Token); row.State != store.Queued {
		t.Fatalf("row state %s, want queued", row.State)
	}
	if got2, err := r.m.CaptureStart(bg, it.Token); err != nil || got2.State != store.Queued {
		t.Fatalf("a second start: %+v %v", got2, err)
	}
}

func TestCaptureUndoRemovesUnfinished(t *testing.T) {
	r := captureRig(t)
	files := &recordFiles{}
	r.m.Files = files
	it := captured(t, r)
	id := tokenJob(t, r, it.Token).ID
	ref := r.ref(t, id)
	r.e.setState(ref, "active")
	r.event(ref, engine.KindStart)
	if err := r.m.CaptureUndo(bg, it.Token); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, id); got.State != store.Removed {
		t.Fatalf("state %s", got.State)
	}
	if len(files.got) != 1 {
		t.Fatalf("file removes %v, want the staging files trashed", files.got)
	}
	if _, err := r.m.CaptureStart(bg, it.Token); !errors.Is(err, ErrCaptureGone) {
		t.Fatalf("a removed capture: %v", err)
	}
}

func TestCaptureUndoFinishedRefused(t *testing.T) {
	r := captureRig(t)
	files := &recordFiles{}
	r.m.Files = files
	it := captured(t, r)
	j := tokenJob(t, r, it.Token)
	stageFiles(t, j, map[string]string{"f.iso": "x"})
	r.complete(t, j, "f.iso")
	if err := r.m.CaptureUndo(bg, it.Token); !errors.Is(err, ErrCaptureFinished) {
		t.Fatalf("err = %v", err)
	}
	if got := tokenJob(t, r, it.Token); got.State != store.Done || len(files.got) != 0 {
		t.Fatalf("state %s, removes %v", got.State, files.got)
	}
}

func TestCaptureUndoUnknownToken(t *testing.T) {
	r := captureRig(t)
	captured(t, r)
	if err := r.m.CaptureUndo(bg, strings.Repeat("ab", 16)); !errors.Is(err, ErrCaptureGone) {
		t.Fatalf("err = %v", err)
	}
	// A job added the normal way has no token, so no token reaches it.
	j := r.add(t, AddParams{URIs: []string{"http://example.com/other"}})
	if err := r.m.CaptureUndo(bg, j.ID); err == nil {
		t.Fatal("undo by job id")
	}
}

func TestCaptureStatusOnlyOwnTokens(t *testing.T) {
	r := captureRig(t)
	a := captured(t, r)
	p := cap1()
	p.URL, p.NameHint, p.Size = "https://dl.example.com/g.iso", "g.iso", 5
	res, _ := r.m.Capture(bg, p)
	other := r.add(t, AddParams{URIs: []string{"http://example.com/other"}})
	items, err := r.m.CaptureStatus(bg, []string{a.Token, res.Item.Token, strings.Repeat("0", 32)})
	if err != nil || len(items) != 2 {
		t.Fatalf("%+v %v", items, err)
	}
	for _, it := range items {
		if it.Num == other.Num || it.Token == "" {
			t.Fatalf("item %+v", it)
		}
	}
	var br *BadRequestError
	if _, err := r.m.CaptureStatus(bg, []string{a.Token, "NOT-A-TOKEN"}); !errors.As(err, &br) {
		t.Fatalf("malformed: %v", err)
	}
	if items, err := r.m.CaptureStatus(bg, nil); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty: %#v %v", items, err)
	}
}

func TestCaptureStatusCap(t *testing.T) {
	r := captureRig(t)
	toks := make([]string, 51)
	for i := range toks {
		toks[i] = strings.Repeat("a", 32)
	}
	var br *BadRequestError
	if _, err := r.m.CaptureStatus(bg, toks); !errors.As(err, &br) {
		t.Fatalf("err = %v", err)
	}
}

func removedHeader(t *testing.T, r *rig, id string) (string, store.State) {
	t.Helper()
	j := r.get(t, id)
	return j.Options["header"], j.State
}

func TestCaptureUndoDropsCookie(t *testing.T) {
	r := captureRig(t)
	res, err := r.m.Capture(bg, cap1())
	if err != nil {
		t.Fatal(err)
	}
	js, _ := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
	if err := r.m.CaptureUndo(bg, res.Item.Token); err != nil {
		t.Fatal(err)
	}
	if h, st := removedHeader(t, r, js[0].ID); st != store.Removed || h != "" {
		t.Fatalf("state %s, header %q", st, h)
	}
}

func TestRemoveWithoutUndoDropsSecrets(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Remove.UndoSeconds = 0
	j := r.add(t, AddParams{URIs: []string{"https://dl.example.com/a.iso"}, Options: map[string]string{"header": "Cookie: a=SECRET"}})
	if _, _, err := r.m.Remove(bg, []string{j.ID}, false); err != nil {
		t.Fatal(err)
	}
	if h, st := removedHeader(t, r, j.ID); st != store.Removed || h != "" {
		t.Fatalf("state %s, header %q", st, h)
	}
}

func TestRemoveScrubsWhenWindowEnds(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Remove.UndoSeconds = 1
	j := r.add(t, AddParams{URIs: []string{"https://dl.example.com/a.iso"}, Options: map[string]string{"header": "Cookie: a=SECRET"}})
	if _, _, err := r.m.Remove(bg, []string{j.ID}, false); err != nil {
		t.Fatal(err)
	}
	if h, _ := removedHeader(t, r, j.ID); h == "" {
		t.Fatal("dropped inside the undo window")
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if h, _ := removedHeader(t, r, j.ID); h == "" {
			return
		}
	}
	t.Fatal("the cookie outlived the undo window")
}

func TestCaptureUndoJobFinishesMeanwhile(t *testing.T) {
	r := captureRig(t)
	res, err := r.m.Capture(bg, cap1())
	if err != nil {
		t.Fatal(err)
	}
	js, _ := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
	r.m.afterTokenRead = func() {
		r.m.st.UpdateJob(bg, js[0].ID, func(x *store.Job) error { x.State = store.Done; return nil })
	}
	if err := r.m.CaptureUndo(bg, res.Item.Token); !errors.Is(err, ErrCaptureFinished) {
		t.Fatalf("err %v", err)
	}
	if _, st := removedHeader(t, r, js[0].ID); st != store.Done {
		t.Fatalf("state %s", st)
	}
}

func TestCaptureOnExistsOverwriteRenames(t *testing.T) {
	r := captureRig(t)
	r.m.s.Load().Reliability.Duplicates = "allow"
	r.m.s.Load().Downloads.OnExists = "overwrite"
	var trashed []string
	r.m.trash = func(p string) (trash.Entry, error) { trashed = append(trashed, p); return trash.Entry{}, nil }
	os.WriteFile(filepath.Join(r.dir, "f.iso"), []byte("mine"), 0o600)
	if _, err := r.m.Capture(bg, cap1()); err != nil {
		t.Fatal(err)
	}
	if len(trashed) != 0 {
		t.Fatalf("a capture trashed %v", trashed)
	}
}
