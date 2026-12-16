package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// maxReResolves bounds how often one job's link is repaired by itself.
const maxReResolves = 3

// entryOf is the job's private resolver entry, if it has one.
func entryOf(j *store.Job) (resolverEntry, bool) {
	var e resolverEntry
	raw := j.Options[ResolverOption]
	if raw == "" || json.Unmarshal([]byte(raw), &e) != nil || e.Page == "" {
		return resolverEntry{}, false
	}
	return e, true
}

// reResolve asks the resolver again for the job's page and points the job at
// the new link and headers, keeping its progress and its resolver entry (with
// the count raised). The resolver runs without mu.
func (m *Manager) reResolve(ctx context.Context, id string) (*store.Job, error) {
	ctx = context.WithoutCancel(ctx) // see Add
	j, err := m.st.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}
	e, ok := entryOf(j)
	if !ok {
		return nil, &BadRequestError{errors.New("the job did not come from a video page")}
	}
	var cookies []cookieRecord
	if raw := j.Options["cookies"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &cookies); err != nil {
			return nil, errors.New("the saved page cookies are unreadable")
		}
	}
	rep := m.video.detectTools(ctx, *m.s.Load())
	if !rep.Found() {
		return nil, &BadRequestError{errors.New(noYtdlpMessage)}
	}
	pk, err := m.pickPage(ctx, rep, e.Page, e.Selector, cookies)
	if errors.Is(err, ErrUnsupportedURL) {
		return nil, &BadRequestError{err}
	}
	if err != nil {
		return nil, err
	}
	e.Count++
	e.Version = rep.Version
	entry, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	var headers []string
	for h := range strings.Lines(j.Options["header"]) {
		h = strings.TrimSpace(h)
		name, _, _ := strings.Cut(h, ":")
		if h != "" && !slices.ContainsFunc(resolvedHeaders, func(k string) bool { return strings.EqualFold(k, strings.TrimSpace(name)) }) {
			headers = append(headers, h)
		}
	}
	headers = append(headers, pickHeaders(pk)...)
	return m.refresh(ctx, id, pk.URL, map[string]string{"header": strings.Join(headers, "\n"), ResolverOption: string(entry)}, "link repaired")
}

// repairLink is the link-expired hook: it re-resolves a job that just failed.
// A page that no longer resolves to one plain file ends the job with the
// video-module message; any other failure leaves the job as it failed.
func (m *Manager) repairLink(ctx context.Context, id string) {
	defer m.reresolving.Done()
	_, err := m.reResolve(ctx, id)
	if err == nil {
		return
	}
	if !errors.Is(err, ErrNeedsVideoModule) {
		m.log.Warn("repair an expired link", "job", id, "err", err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, err := m.st.GetJob(ctx, id); err == nil && j.State == store.Error {
		m.set(ctx, j, "error", videoModuleMessage, func(x *store.Job) {
			kind, msg := "video-module", videoModuleMessage
			x.ErrorKind, x.ErrorCode, x.ErrorMsg = &kind, nil, &msg
		})
	}
}

// jobByResolverPage is the newest job that came from page and waits for the
// user or for a retry: queued, paused, failed or retry-wait. Nil when none.
func (m *Manager) jobByResolverPage(ctx context.Context, page string) (*store.Job, error) {
	js, err := m.st.ListJobs(ctx, store.Filter{States: []store.State{store.Queued, store.Paused, store.Error, store.RetryWait}})
	if err != nil {
		return nil, err
	}
	var best *store.Job
	for _, j := range js {
		if e, ok := entryOf(j); ok && e.Page == page && (best == nil || j.CreatedAt.After(best.CreatedAt) || j.CreatedAt.Equal(best.CreatedAt) && j.Num > best.Num) {
			best = j
		}
	}
	return best, nil
}
