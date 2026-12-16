package browser

import (
	"errors"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

// pageReq is the message the extension sends for a video page.
func pageReq(cookie map[string]any) map[string]any {
	return req("capture", map[string]any{"capture": map[string]any{"page": map[string]any{
		"url":        "https://v.test/watch",
		"cookies":    []any{cookie},
		"user_agent": "UA/1",
		"browser":    "chromium",
	}}})
}

func TestServePageRelaysEveryCookieField(t *testing.T) {
	f := &fakeCap{result: daemon.CaptureResult{Outcome: daemon.OutcomeRefreshed, Refreshed: true, Item: daemon.CaptureItem{Token: "t", Name: "v"}}}
	rs := serve(t, f, nil, nil, pageReq(map[string]any{
		"name": "sid", "value": "abc", "domain": ".v.test", "path": "/", "secure": true, "httpOnly": true, "expirationDate": 1893456000.5,
	}))
	if len(rs) != 1 || !rs[0].OK || !rs[0].Refreshed || rs[0].Outcome != daemon.OutcomeRefreshed || rs[0].Item.Name != "v" {
		t.Fatalf("replies %+v", rs)
	}
	if len(f.pages) != 1 || len(f.got) != 0 {
		t.Fatalf("pages %d, adds %d", len(f.pages), len(f.got))
	}
	want := daemon.CaptureCookie{Name: "sid", Value: "abc", Domain: ".v.test", Path: "/", Secure: true, HTTPOnly: true, Expires: 1893456000.5}
	p := f.pages[0]
	if p.URL != "https://v.test/watch" || p.UserAgent != "UA/1" || p.Browser != "chromium" || len(p.Cookies) != 1 || p.Cookies[0] != want {
		t.Fatalf("page %+v", p)
	}
}

func TestServePageCookieWithoutExpiry(t *testing.T) {
	f := &fakeCap{}
	rs := serve(t, f, nil, nil, pageReq(map[string]any{"name": "a", "value": "b", "domain": "v.test", "path": "/", "secure": false, "httpOnly": false}))
	if !rs[0].OK || len(f.pages) != 1 || f.pages[0].Cookies[0].Expires != 0 {
		t.Fatalf("replies %+v pages %+v", rs, f.pages)
	}
}

// A capture message without a page is the old framing and still adds a download.
func TestServeNoPageStillCaptures(t *testing.T) {
	f := &fakeCap{result: daemon.CaptureResult{Outcome: daemon.OutcomeStarted}}
	rs := serve(t, f, nil, nil, capReq("sid=1"))
	if !rs[0].OK || rs[0].Refreshed || len(f.got) != 1 || len(f.pages) != 0 || f.got[0].URL != "https://x.test/f.iso" || f.got[0].Cookie != "sid=1" {
		t.Fatalf("replies %+v adds %+v pages %+v", rs, f.got, f.pages)
	}
}

func TestServePageRefusesWhatThePageMayNotChoose(t *testing.T) {
	m := pageReq(map[string]any{"name": "a", "value": "b", "domain": "v.test", "path": "/"})
	m["capture"].(map[string]any)["page"].(map[string]any)["dir"] = "/etc"
	m2 := pageReq(map[string]any{"name": "a", "value": "b", "domain": "v.test", "path": "/"})
	m2["capture"].(map[string]any)["page"].(map[string]any)["force"] = true
	m3 := pageReq(map[string]any{"name": "a", "value": "b", "domain": "v.test", "path": "/"})
	m3["capture"].(map[string]any)["url"] = "https://x.test/f.iso" // a download and a page together
	f := &fakeCap{}
	rs := serve(t, f, nil, nil, m, m2, m3)
	for i, r := range rs {
		if r.OK || r.Error.Code != ErrBadRequest {
			t.Errorf("message %d: reply %+v", i, r)
		}
	}
	if len(f.pages) != 0 || len(f.got) != 0 {
		t.Fatalf("a refused message reached the daemon: %+v %+v", f.pages, f.got)
	}
}

func TestServePageErrorTextVerbatim(t *testing.T) {
	const text = "this page needs the video module, planned for a later release"
	f := &fakeCap{err: &daemon.BadRequestError{Err: errors.New(text)}}
	rs := serve(t, f, nil, nil, pageReq(map[string]any{"name": "a", "value": "b", "domain": "v.test", "path": "/"}))
	if rs[0].OK || rs[0].Error.Code != ErrBadRequest || rs[0].Error.Text != text {
		t.Fatalf("reply %+v", rs[0])
	}
}

func TestServePageKeepsCookiesOutOfText(t *testing.T) {
	const secret = "SECRET-PAGE-COOKIE-91ac"
	f := &fakeCap{err: errors.New("failed with " + secret)}
	rs := serve(t, f, nil, nil, pageReq(map[string]any{"name": "sid", "value": secret, "domain": "v.test", "path": "/"}))
	if rs[0].OK || strings.Contains(rs[0].Error.Text, secret) {
		t.Fatalf("reply %+v", rs[0])
	}
}
