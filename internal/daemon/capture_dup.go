package daemon

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/fsinfo"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// captureKnown handles a capture of something lazyaria already has: it
// repairs a stalled job whose link expired (clicking the download again
// sends a fresh link), or reports the duplicate. done is false when the
// capture is new. Under captureMu.
func (m *Manager) captureKnown(ctx context.Context, p CaptureParams) (res CaptureResult, done bool, err error) {
	s := m.s.Load()
	name := captureName(p)
	if name == "" {
		name = displayName("", []string{p.URL})
	}
	name = textutil.SanitizeName(name, fsinfo.IsFAT(s.Downloads.Dir))

	// A refresh needs a known size (same name and an unknown size could be a
	// different file), a job a capture made, and the same site: a page must
	// not steer another download, or its credentials, to a host of its own.
	if j, err := m.st.FindByNameSize(ctx, name, p.Size, store.Paused, store.Error, store.RetryWait); err == nil && j.CaptureFrom != nil && sameSite(j, p) && !isBT(j.Kind) && !strings.HasPrefix(strings.ToLower(p.URL), "magnet:") {
		cookie := ""
		if p.Cookie != "" {
			cookie = "Cookie: " + p.Cookie
		}
		j, err := m.refresh(ctx, j.ID, p.URL, map[string]string{"header": cookie, "referer": p.Referer, "user-agent": p.UserAgent,
			"http-user": "", "http-passwd": "", "ftp-user": "", "ftp-passwd": ""}, "from "+p.Browser)
		if err != nil {
			return CaptureResult{}, true, err
		}
		return CaptureResult{Outcome: OutcomeRefreshed, Item: m.captureItem(j, "")}, true, nil
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return CaptureResult{}, true, err
	}

	if p.Again || s.Reliability.Duplicates == "allow" {
		return CaptureResult{}, false, nil
	}
	j, err := m.st.FindByNameSize(ctx, name, p.Size, store.Queued, store.Active, store.Seeding, store.Done)
	if errors.Is(err, store.ErrNotFound) {
		j = m.findDuplicate(ctx, []string{p.URL})
	} else if err != nil {
		return CaptureResult{}, true, err
	}
	if j == nil {
		return CaptureResult{}, false, nil
	}
	return CaptureResult{Outcome: OutcomeDuplicate, Item: m.captureItem(j, "")}, true, nil
}

// sameSite is true when the capture's link or referer is on a host the job
// already uses: its link's or its referrer's. Ports are ignored.
func sameSite(j *store.Job, p CaptureParams) bool {
	have := map[string]bool{}
	for _, u := range j.URIs {
		have[hostOf(u)] = true
	}
	if j.Referrer != nil {
		have[hostOf(*j.Referrer)] = true
	}
	delete(have, "")
	return have[hostOf(p.URL)] || have[hostOf(p.Referer)]
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
