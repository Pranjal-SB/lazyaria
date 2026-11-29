package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// Capture adds a download the browser extension sent. The page chose most
// of the params, so checkCapture runs first; the browser can never pick a
// folder, aria2 options, force or start_paused.
func (m *Manager) Capture(ctx context.Context, p CaptureParams) (CaptureResult, error) {
	if err := checkCapture(&p); err != nil {
		return CaptureResult{}, err
	}
	m.captureMu.Lock()
	defer m.captureMu.Unlock()
	if res, done, err := m.captureKnown(ctx, p); done {
		return res, err
	}
	return m.captureNew(ctx, p)
}

// captureNew adds the job. Under captureMu.
func (m *Manager) captureNew(ctx context.Context, p CaptureParams) (CaptureResult, error) {
	opts := map[string]string{}
	if p.Cookie != "" {
		opts["header"] = "Cookie: " + p.Cookie
	}
	if p.Referer != "" {
		opts["referer"] = p.Referer
	}
	if p.UserAgent != "" {
		opts["user-agent"] = p.UserAgent
	}
	ap := AddParams{URIs: []string{p.URL}, Options: opts, Total: p.Size, Force: true, Out: captureName(p)}
	s := m.s.Load()
	asked := s.Capture.Confirm == "ask" || s.Downloads.StartPaused
	ap.StartPaused = asked
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return CaptureResult{}, err
	}
	token := hex.EncodeToString(b)
	j, err := m.add(ctx, ap, addExtra{token: token, from: p.Browser, referrer: p.Referer, existsAskIsRename: true})
	if err != nil {
		return CaptureResult{}, err
	}
	out := OutcomeStarted
	if asked {
		out = OutcomeAsked
	}
	return CaptureResult{Outcome: out, Item: m.captureItem(j, token)}, nil
}

// captureName is the sanitized name hint, or "" for none. The browser has
// applied Content-Disposition already, so its name is the best one.
func captureName(p CaptureParams) string {
	if p.NameHint == "" {
		return ""
	}
	n := textutil.SanitizeName(p.NameHint, false)
	if n == "download" && p.NameHint != "download" {
		return "" // nothing of the hint survived
	}
	return n
}

// captureItem is what a capture shows the browser about j, with live
// progress. token is empty for a job this capture did not create.
func (m *Manager) captureItem(j *store.Job, token string) CaptureItem {
	d := m.decorate(j)
	it := CaptureItem{Token: token, Num: d.Num, Name: d.Name, State: d.State, Label: d.Label}
	if d.DoneBytes != nil {
		it.Done = *d.DoneBytes
	}
	if d.TotalBytes != nil {
		it.Total = *d.TotalBytes
	}
	return it
}
