package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"strings"
)

// maxPageCookies bounds the cookies a page may hand over; the byte total is
// bounded by maxCaptureCookie like a capture's Cookie header.
const maxPageCookies = 512

// CapturePage adds a video page the browser extension sent, or renews the
// link of a job already made from the same page. The page chose its fields,
// so they are checked first; it can never pick a folder, aria2 options,
// force or start_paused.
func (m *Manager) CapturePage(ctx context.Context, p CapturePageParams) (CaptureResult, error) {
	cookies, err := checkCapturePage(p)
	if err != nil {
		return CaptureResult{}, err
	}
	m.captureMu.Lock()
	defer m.captureMu.Unlock()
	if j, err := m.jobByResolverPage(ctx, p.URL); err != nil {
		return CaptureResult{}, err
	} else if j != nil {
		j, err = m.reResolve(ctx, j.ID)
		if err != nil {
			return CaptureResult{}, err
		}
		return CaptureResult{Outcome: OutcomeRefreshed, Item: m.captureItem(j, ""), Refreshed: true}, nil
	}
	ap := AddParams{URIs: []string{p.URL}, Video: true, Force: true, Confirm: true}
	ap, x, err := m.resolveAdd(ctx, ap, cookies)
	if err != nil {
		return CaptureResult{}, err
	}
	asked := m.s.Load().Capture.Confirm == "ask" || m.s.Load().Downloads.StartPaused
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return CaptureResult{}, err
	}
	token := hex.EncodeToString(b)
	x.token, x.from, x.alwaysRename = token, p.Browser, true
	j, err := m.add(ctx, ap, x)
	if err != nil {
		return CaptureResult{}, err
	}
	out := OutcomeStarted
	if asked {
		out = OutcomeAsked
	}
	return CaptureResult{Outcome: out, Item: m.captureItem(j, token)}, nil
}

// checkCapturePage applies capture.add's rules to a page and returns its
// cookies as the resolver's records. Only http and https pages are taken.
func checkCapturePage(p CapturePageParams) ([]cookieRecord, error) {
	c := CaptureParams{URL: p.URL, UserAgent: p.UserAgent, Browser: p.Browser}
	if err := checkCapture(&c); err != nil {
		return nil, err
	}
	if u, err := url.Parse(p.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, badField("url", "must be an http or https link")
	}
	if len(p.Cookies) > maxPageCookies {
		return nil, badField("cookies", "holds more than %d cookies", maxPageCookies)
	}
	size := 0
	recs := make([]cookieRecord, 0, len(p.Cookies))
	for _, k := range p.Cookies {
		for _, v := range []string{k.Name, k.Value, k.Domain, k.Path} {
			size += len(v)
			if strings.ContainsAny(v, "\x00\r\n") {
				return nil, badField("cookies", "contain a control character; they were refused")
			}
		}
		recs = append(recs, cookieRecord{Name: k.Name, Value: k.Value, Domain: k.Domain, Path: k.Path, Secure: k.Secure, HTTPOnly: k.HTTPOnly, Expires: int64(k.Expires)})
	}
	if size > maxCaptureCookie {
		return nil, badField("cookies", "are larger than %d bytes", maxCaptureCookie)
	}
	return recs, nil
}
