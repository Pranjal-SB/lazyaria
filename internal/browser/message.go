package browser

import (
	"encoding/json"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

// Request is a message from the extension to the native messaging host.
type Request struct {
	Type     string       `json:"type"` // hello|capture|start|undo|status
	Protocol int          `json:"protocol"`
	Version  string       `json:"version"`
	Capture  *CaptureBody `json:"capture,omitempty"`
	Token    string       `json:"token,omitempty"`
	Tokens   []string     `json:"tokens,omitempty"`
}

// CaptureBody is the body of a capture message: a captured download, or a
// video page under "page". An old extension sends no page.
type CaptureBody struct {
	daemon.CaptureParams
	Page *daemon.CapturePageParams `json:"page,omitempty"`
}

// Reply is the host's answer. Version is lazyaria's, not the extension's.
type Reply struct {
	OK        bool                 `json:"ok"`
	Protocol  int                  `json:"protocol"`
	Version   string               `json:"version"`
	Outcome   string               `json:"outcome,omitempty"`
	Refreshed bool                 `json:"refreshed,omitempty"`
	Item      *daemon.CaptureItem  `json:"item,omitempty"`
	Items     []daemon.CaptureItem `json:"items"`
	Error     *ReplyError          `json:"error,omitempty"`
}

// MarshalJSON sends a nil Items as [], so the extension never sees null.
func (r Reply) MarshalJSON() ([]byte, error) {
	type plain Reply
	if r.Items == nil {
		r.Items = []daemon.CaptureItem{}
	}
	return json.Marshal(plain(r))
}

// ReplyError is a failure with a code the extension branches on and a full
// sentence for the user that ends in a fix.
type ReplyError struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// Host error codes.
const (
	ErrProtocol    = "protocol_mismatch"
	ErrBadRequest  = "bad_request"
	ErrUnreachable = "daemon_unreachable"
	ErrDaemonOld   = "daemon_old"
	ErrGone        = "gone"
	ErrFinished    = "finished"
	ErrNoSpace     = "no_space"
	ErrInternal    = "internal"
)
