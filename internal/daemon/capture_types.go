package daemon

import (
	"errors"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// CaptureParams is a download the browser extension captured. The daemon
// checks every field (see capture.add); a page chooses most of them.
type CaptureParams struct {
	URL       string `json:"url"`
	Referer   string `json:"referer,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	Cookie    string `json:"cookie,omitempty"`
	NameHint  string `json:"name_hint,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Browser   string `json:"browser"`
	Again     bool   `json:"again,omitempty"`
}

// CaptureItem is what a capture shows the browser about one job. Token is
// set only for a job the capture itself created.
type CaptureItem struct {
	Token string      `json:"token,omitempty"`
	Num   int64       `json:"num"`
	Name  string      `json:"name"`
	State store.State `json:"state"`
	Label string      `json:"label"`
	Done  int64       `json:"done"`
	Total int64       `json:"total"` // 0 = unknown
}

// CaptureCookie is one cookie of a video page, in the field names the
// extension sends (the browser's cookie record).
type CaptureCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Secure   bool    `json:"secure"`
	HTTPOnly bool    `json:"httpOnly"`
	Expires  float64 `json:"expirationDate,omitempty"` // seconds since the epoch; absent for a session cookie
}

// CapturePageParams is a video page the browser extension sent. The page
// can choose none of folder, aria2 options, force or start_paused.
type CapturePageParams struct {
	URL       string          `json:"url"`
	Cookies   []CaptureCookie `json:"cookies"`
	UserAgent string          `json:"user_agent"`
	Browser   string          `json:"browser"`
}

type CaptureResult struct {
	Outcome   string      `json:"outcome"`
	Item      CaptureItem `json:"item"`
	Refreshed bool        `json:"refreshed,omitempty"` // the page was already queued and its link was renewed
}

const (
	OutcomeStarted   = "started"
	OutcomeAsked     = "asked"
	OutcomeRefreshed = "refreshed"
	OutcomeDuplicate = "duplicate"
)

var (
	ErrCaptureGone     = errors.New("lazyaria no longer has this download")
	ErrCaptureFinished = errors.New("the download has finished, so it can no longer be undone")
)
