package daemon

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

const pageURL = "https://example.com/watch/1"

func pageRig(t *testing.T) *rig {
	r, _ := videoRig(t, "single.json", true, true)
	r.m.s.Load().Downloads.Dir = r.dir
	r.m.RuntimeDir = t.TempDir()
	return r
}

func page1() CapturePageParams {
	return CapturePageParams{
		URL: pageURL, UserAgent: "Mozilla/5.0", Browser: "chromium",
		Cookies: []CaptureCookie{{Name: "sid", Value: "SECRET-PAGE-COOKIE", Domain: ".example.com", Path: "/", Secure: true, HTTPOnly: true, Expires: 1893456000.5}},
	}
}

func TestCapturePageStarts(t *testing.T) {
	r := pageRig(t)
	res, err := r.m.CapturePage(bg, page1())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeStarted || res.Refreshed || len(res.Item.Token) != 32 {
		t.Fatalf("result %+v", res)
	}
	js, err := r.st.ListJobs(bg, store.Filter{CaptureTokens: []string{res.Item.Token}})
	if err != nil || len(js) != 1 {
		t.Fatalf("lookup by token: %v %v", js, err)
	}
	row := js[0]
	if row.URIs[0] != "https://media.example.com/clip.mp4?token=abc" || *row.CaptureFrom != "chromium" {
		t.Fatalf("row %+v", row)
	}
	var cookies []cookieRecord
	if err := json.Unmarshal([]byte(row.Options["cookies"]), &cookies); err != nil || len(cookies) != 1 || cookies[0].Value != "SECRET-PAGE-COOKIE" || cookies[0].Expires != 1893456000 {
		t.Fatalf("stored cookies %q: %v", row.Options["cookies"], err)
	}
	if m, _ := filepath.Glob(filepath.Join(r.m.RuntimeDir, cookieDirPrefix+"*")); len(m) != 0 {
		t.Errorf("cookie folder left behind: %v", m)
	}
}

func TestCapturePageAskMode(t *testing.T) {
	r := pageRig(t)
	r.m.s.Load().Capture.Confirm = "ask"
	res, err := r.m.CapturePage(bg, page1())
	if err != nil || res.Outcome != OutcomeAsked || res.Item.State != store.Paused {
		t.Fatalf("result %+v, %v", res, err)
	}
}

func TestCapturePageRefusesBadFields(t *testing.T) {
	r := pageRig(t)
	for name, mod := range map[string]func(*CapturePageParams){
		"ftp":        func(p *CapturePageParams) { p.URL = "ftp://example.com/v" },
		"magnet":     func(p *CapturePageParams) { p.URL = "magnet:?xt=urn:btih:abc" },
		"file":       func(p *CapturePageParams) { p.URL = "file:///etc/passwd" },
		"empty":      func(p *CapturePageParams) { p.URL = "" },
		"long url":   func(p *CapturePageParams) { p.URL = "https://example.com/" + strings.Repeat("a", maxCaptureURL) },
		"browser":    func(p *CapturePageParams) { p.Browser = "Bad Name" },
		"long agent": func(p *CapturePageParams) { p.UserAgent = strings.Repeat("a", maxCaptureUA+1) },
		"newline":    func(p *CapturePageParams) { p.UserAgent = "a\nb" },
		"cookie nl":  func(p *CapturePageParams) { p.Cookies[0].Value = "a\nb" },
		"cookie big": func(p *CapturePageParams) { p.Cookies[0].Value = strings.Repeat("a", maxCaptureCookie) },
		"too many": func(p *CapturePageParams) {
			p.Cookies = make([]CaptureCookie, maxPageCookies+1)
		},
	} {
		p := page1()
		mod(&p)
		_, err := r.m.CapturePage(bg, p)
		if _, ok := err.(*BadRequestError); !ok {
			t.Errorf("%s: err = %v, want a bad request", name, err)
		}
	}
	if js, _ := r.st.ListJobs(bg, store.Filter{}); len(js) != 0 {
		t.Fatalf("a refused page added %d jobs", len(js))
	}
}

func TestCapturePageAgainRefreshesWithoutDuplicate(t *testing.T) {
	r := pageRig(t)
	r.m.s.Load().Capture.Confirm = "ask"
	first, err := r.m.CapturePage(bg, page1())
	if err != nil || first.Outcome != OutcomeAsked {
		t.Fatalf("first %+v, %v", first, err)
	}
	again, err := r.m.CapturePage(bg, page1())
	if err != nil {
		t.Fatal(err)
	}
	if !again.Refreshed || again.Outcome != OutcomeRefreshed || again.Item.Num != first.Item.Num {
		t.Fatalf("again %+v, first %+v", again, first)
	}
	js, _ := r.st.ListJobs(bg, store.Filter{})
	if len(js) != 1 {
		t.Fatalf("%d jobs after clicking again, want 1", len(js))
	}
	var e resolverEntry
	if err := json.Unmarshal([]byte(js[0].Options[ResolverOption]), &e); err != nil || e.Count != 1 || e.Page != pageURL {
		t.Fatalf("entry %+v, %v", e, err)
	}
}

func TestCapturePageChoosesNothingForTheJob(t *testing.T) {
	r := pageRig(t)
	res, err := r.m.CapturePage(bg, page1())
	if err != nil {
		t.Fatal(err)
	}
	row := r.get(t, tokenJob(t, r, res.Item.Token).ID)
	for k := range row.Options {
		switch k {
		case "header", "cookies", ResolverOption, "file-allocation":
		default:
			t.Errorf("unexpected option %q on a page capture", k)
		}
	}
	if row.Dir != r.dir {
		t.Errorf("dir = %q, want the configured folder", row.Dir)
	}
	// The daemon sets force, so a running job for the same page does not refuse a second click.
	if _, err := r.m.CapturePage(bg, page1()); err != nil {
		t.Fatalf("second click: %v", err)
	}
}
