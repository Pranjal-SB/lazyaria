package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/store"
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
