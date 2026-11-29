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

// DisallowUnknownFields makes jrpc2 refuse a field CaptureParams lacks.
func (*CaptureParams) DisallowUnknownFields() {}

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

type CaptureResult struct {
	Outcome string      `json:"outcome"`
	Item    CaptureItem `json:"item"`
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
