package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/creachadair/jrpc2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/logging"
)

// ErrAutoStartOff is what a failed dial wraps when daemon.auto_start is off,
// so the host can say how to start the daemon.
var ErrAutoStartOff = errors.New("lazyaria is not running and daemon.auto_start is off; start it with `lazyaria daemon`")

// ConfigError is what a dial returns when lazyaria's own config cannot be
// read, so the host can still answer and name the problem.
type ConfigError struct{ Err error }

func (e *ConfigError) Error() string { return e.Err.Error() }
func (e *ConfigError) Unwrap() error { return e.Err }

// callTimeout bounds one request's dial and daemon call, so a stuck daemon
// cannot hang the host and the extension; tests shorten it.
var callTimeout = 30 * time.Second

// Capturer is the daemon side of the host: the capture calls.
type Capturer interface {
	CaptureAdd(context.Context, daemon.CaptureParams) (daemon.CaptureResult, error)
	CapturePage(context.Context, daemon.CapturePageParams) (daemon.CaptureResult, error)
	CaptureStart(context.Context, string) (daemon.CaptureItem, error)
	CaptureUndo(context.Context, string) error
	CaptureStatus(context.Context, []string) ([]daemon.CaptureItem, error)
	Close() error
}

// Serve answers native messages from in on out until in ends. It dials the
// daemon on the first message that needs it, and once only. It never logs a
// request body.
func Serve(ctx context.Context, in io.Reader, out io.Writer, dial func(context.Context) (Capturer, error), version string, log *slog.Logger) error {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	h := &host{dial: dial, version: version, log: log}
	defer h.close()
	for {
		raw, err := ReadMessage(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			h.reply(out, h.fail(ErrBadRequest, "lazyaria could not read the message from the browser: "+err.Error()+". Restart the browser."))
			return err
		}
		if err := WriteMessage(out, h.handle(ctx, raw)); err != nil {
			return err
		}
	}
}

type host struct {
	dial    func(context.Context) (Capturer, error)
	cap     Capturer
	version string
	log     *slog.Logger
	cookie  string // of the request being handled, to keep it out of any text
}

func (h *host) close() {
	if h.cap != nil {
		h.cap.Close()
	}
}

func (h *host) reply(out io.Writer, r Reply) { _ = WriteMessage(out, r) }

func (h *host) ok() Reply { return Reply{OK: true, Protocol: CaptureProtocol, Version: h.version} }

func (h *host) fail(code, text string) Reply {
	r := h.ok()
	r.OK = false
	r.Error = &ReplyError{Code: code, Text: h.scrub(text)}
	return r
}

// scrub keeps the request's cookie, and anything shaped like a credential,
// out of text that leaves the host.
func (h *host) scrub(s string) string {
	s = logging.Redact(s)
	if h.cookie != "" {
		s = strings.ReplaceAll(s, h.cookie, "***")
		for _, pair := range strings.Split(h.cookie, ";") {
			if _, v, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && len(v) >= 4 {
				s = strings.ReplaceAll(s, v, "***")
			}
		}
	}
	return s
}

func (h *host) handle(ctx context.Context, raw []byte) Reply {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	h.cookie = ""
	var req Request
	dec := json.NewDecoder(bytes.NewReader(raw))
	// encoding/json matches keys case-insensitively and keeps the last of a
	// duplicate; that is accepted here, the fields are checked after decoding.
	dec.DisallowUnknownFields()
	err := dec.Decode(&req)
	if _, terr := dec.Token(); err == nil && terr != io.EOF {
		err = errors.New("trailing data")
	}
	if req.Capture != nil {
		h.cookie = req.Capture.Cookie
		if pg := req.Capture.Page; pg != nil {
			h.cookie = pageCookies(pg.Cookies)
		}
	}
	if err != nil {
		h.log.Warn("nm-host: bad message", "err", h.scrub(err.Error()))
		return h.fail(ErrBadRequest, "lazyaria could not understand the browser's message ("+err.Error()+"). Restart the browser to update the extension.")
	}
	if req.Protocol != CaptureProtocol {
		return h.fail(ErrProtocol, h.protocolText(req.Protocol))
	}
	if req.Type == "hello" {
		return h.ok()
	}
	if req.Type == "capture" && req.Capture == nil {
		return h.fail(ErrBadRequest, "The capture message had no download in it. Restart the browser to update the extension.")
	}
	page := req.Type == "capture" && req.Capture.Page != nil
	if page && req.Capture.CaptureParams != (daemon.CaptureParams{}) {
		return h.fail(ErrBadRequest, "The capture message held both a download and a page. Restart the browser to update the extension.")
	}
	if page {
		req.Type = "page"
	}
	switch req.Type {
	case "capture", "page", "start", "undo", "status":
	default:
		return h.fail(ErrBadRequest, fmt.Sprintf("lazyaria does not know the message type %q. Restart the browser to update the extension.", req.Type))
	}
	if h.cap == nil {
		c, err := h.dial(ctx)
		if err != nil {
			return h.fromErr(req.Type, err)
		}
		h.cap = c
	}
	r := h.ok()
	switch req.Type {
	case "capture":
		var res daemon.CaptureResult
		if res, err = h.cap.CaptureAdd(ctx, req.Capture.CaptureParams); err == nil {
			r.Outcome, r.Item = res.Outcome, &res.Item
		}
	case "page":
		var res daemon.CaptureResult
		if res, err = h.cap.CapturePage(ctx, *req.Capture.Page); err == nil {
			r.Outcome, r.Item, r.Refreshed = res.Outcome, &res.Item, res.Refreshed
		}
	case "start":
		var it daemon.CaptureItem
		if it, err = h.cap.CaptureStart(ctx, req.Token); err == nil {
			r.Item = &it
		}
	case "undo":
		err = h.cap.CaptureUndo(ctx, req.Token)
	case "status":
		r.Items, err = h.cap.CaptureStatus(ctx, req.Tokens)
	}
	if err != nil {
		return h.fromErr(req.Type, err)
	}
	return r
}

// pageCookies is a page's cookies as one Cookie header value, so scrub can
// keep every cookie value out of text that leaves the host.
func pageCookies(cs []daemon.CaptureCookie) string {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func (h *host) protocolText(got int) string {
	v := strings.TrimPrefix(h.version, "v")
	if got > CaptureProtocol {
		return "This extension is newer than lazyaria v" + v + ": update lazyaria (`laria update`)."
	}
	return "lazyaria v" + v + " needs a newer extension: restart your browser and lazyaria updates it."
}

// fromErr maps an error from the daemon side onto a host error code.
func (h *host) fromErr(typ string, err error) Reply {
	h.log.Warn("nm-host: request failed", "type", typ, "err", h.scrub(err.Error()))
	var (
		bad *daemon.BadRequestError
		ns  *daemon.NoSpaceError
		je  *jrpc2.Error
		pm  *ipc.ErrProtocolMismatch
		ce  *ConfigError
	)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		// The connection may still owe an answer; drop it so the next request starts clean.
		sent := h.cap != nil // false: the dial itself timed out
		h.close()
		h.cap = nil
		if (typ == "capture" || typ == "page") && sent {
			return h.fail(ErrInternal, "lazyaria did not answer in time, so the download may have been added. Check `laria list` before clicking again.")
		}
		return h.fail(ErrUnreachable, "lazyaria did not answer in time. Run `laria doctor`, then try again.")
	case errors.As(err, &ce):
		return h.fail(ErrInternal, "lazyaria cannot read its config: "+ce.Error()+". Fix the config file (`laria config path` shows where), then try again.")
	case errors.Is(err, daemon.ErrCaptureGone):
		return h.fail(ErrGone, "lazyaria no longer has this download. Start it again from the page.")
	case errors.Is(err, daemon.ErrCaptureFinished):
		return h.fail(ErrFinished, "The download has finished, so it can no longer be undone. Remove it in lazyaria if you do not want it.")
	case errors.As(err, &ns):
		return h.fail(ErrNoSpace, ns.Error()+", then click the download again.")
	case errors.As(err, &bad) && typ == "page":
		return h.fail(ErrBadRequest, bad.Error()) // the daemon's own words: it says what to do
	case errors.As(err, &bad):
		return h.fail(ErrBadRequest, "lazyaria refused this download: "+bad.Error()+". Add the link in lazyaria by hand.")
	case errors.As(err, &pm):
		return h.fail(ErrDaemonOld, "The running lazyaria daemon speaks another protocol ("+pm.Error()+"). Run `laria update`, then try again.")
	case errors.Is(err, ErrAutoStartOff):
		return h.fail(ErrUnreachable, ErrAutoStartOff.Error()+".")
	case errors.Is(err, ipc.ErrUnreachable):
		reason := strings.Trim(strings.TrimPrefix(err.Error(), ipc.ErrUnreachable.Error()), " ():")
		if reason == "" {
			reason = "no daemon answered"
		}
		return h.fail(ErrUnreachable, "lazyaria could not start: "+reason+". Run `laria doctor`.")
	case errors.Is(err, ipc.ErrCutOff):
		return h.fail(ErrInternal, "lazyaria hung up while adding the download, so it may have been added. Check `laria list` before clicking again.")
	case errors.As(err, &je):
		switch je.Code {
		case jrpc2.MethodNotFound:
			return h.fail(ErrDaemonOld, "The running lazyaria daemon is too old for browser capture. It upgrades when idle; run `laria update` to hurry it.")
		case jrpc2.InvalidParams:
			return h.fail(ErrBadRequest, "lazyaria refused this download: "+je.Message+". Add the link in lazyaria by hand.")
		}
	}
	return h.fail(ErrInternal, "lazyaria hit an unexpected problem: "+err.Error()+". Run `laria doctor` and look at `laria logs`.")
}
