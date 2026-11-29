package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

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

const maxCaptureTokens = 50

// tokenOK is a token's shape: 32 lowercase hex characters.
func tokenOK(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// byToken is the job a capture created. A browser only ever reaches jobs
// through tokens; an unknown token, or a removed job, is ErrCaptureGone.
func (m *Manager) byToken(ctx context.Context, token string) (*store.Job, error) {
	if !tokenOK(token) {
		return nil, &BadRequestError{errors.New("token must be 32 lower-case hex characters")}
	}
	js, err := m.st.ListJobs(ctx, store.Filter{IncludeHistory: true, CaptureTokens: []string{token}})
	if err != nil {
		return nil, err
	}
	if len(js) == 0 {
		return nil, ErrCaptureGone
	}
	return js[0], nil
}

// CaptureStart starts a capture that was added paused to ask the user. A
// job in any other state is left as it is.
func (m *Manager) CaptureStart(ctx context.Context, token string) (CaptureItem, error) {
	j, err := m.byToken(ctx, token)
	if err != nil {
		return CaptureItem{}, err
	}
	if j.State == store.Paused {
		if err := m.Resume(ctx, []string{j.ID}); err != nil {
			return CaptureItem{}, err
		}
		if j, err = m.byToken(ctx, token); err != nil {
			return CaptureItem{}, err
		}
	}
	return m.captureItem(j, token), nil
}

// CaptureUndo removes a capture that has not finished, and trashes its
// unfinished files. A finished download is never touched: its file is the
// user's now.
func (m *Manager) CaptureUndo(ctx context.Context, token string) error {
	j, err := m.byToken(ctx, token)
	if err != nil {
		return err
	}
	if m.afterTokenRead != nil {
		m.afterTokenRead()
	}
	// The job may finish between that read and the lock, so remove checks again.
	_, _, err = m.remove(ctx, []string{j.ID}, true, func(x *store.Job) error {
		if x.State == store.Done || x.State == store.Seeding {
			return ErrCaptureFinished
		}
		return nil
	}) // the undo token is dropped: the browser downloads the file itself
	if errors.Is(err, ErrCaptureFinished) {
		return ErrCaptureFinished
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scrubRemoved(context.WithoutCancel(ctx), []string{j.ID}) // nothing can undo it now
	return err
}

// CaptureStatus reports the captures whose tokens are given. An unknown
// token is left out.
func (m *Manager) CaptureStatus(ctx context.Context, tokens []string) ([]CaptureItem, error) {
	if len(tokens) > maxCaptureTokens {
		return nil, &BadRequestError{fmt.Errorf("at most %d tokens at a time", maxCaptureTokens)}
	}
	for _, t := range tokens {
		if !tokenOK(t) {
			return nil, &BadRequestError{errors.New("token must be 32 lower-case hex characters")}
		}
	}
	items := []CaptureItem{}
	if len(tokens) == 0 {
		return items, nil
	}
	js, err := m.st.ListJobs(ctx, store.Filter{IncludeHistory: true, CaptureTokens: tokens})
	if err != nil {
		return nil, err
	}
	for _, j := range js {
		items = append(items, m.captureItem(j, *j.CaptureToken))
	}
	return items, nil
}
