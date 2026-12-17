package browser

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/creachadair/jrpc2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

func frame(t *testing.T, v any) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := WriteMessage(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFrameRoundTrip(t *testing.T) {
	var b bytes.Buffer
	for _, v := range []any{map[string]string{"a": "b"}, "héllo"} {
		if err := WriteMessage(&b, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{`{"a":"b"}`, `"héllo"`} {
		got, err := ReadMessage(&b)
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	if _, err := ReadMessage(&b); err != io.EOF {
		t.Fatalf("end of stream = %v, want io.EOF", err)
	}
}

func TestFrameTooBig(t *testing.T) {
	r := bytes.NewReader(binary.NativeEndian.AppendUint32(nil, MaxMessage+1)) // no body follows
	if _, err := ReadMessage(r); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("err = %v", err)
	}
	if err := WriteMessage(io.Discard, strings.Repeat("x", MaxMessage)); err == nil {
		t.Fatal("a 1 MiB reply was written")
	}
}

func TestCallerAllowed(t *testing.T) {
	id := ChromiumID()
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"chrome-extension://" + id + "/"}, true},
		{[]string{"chrome-extension://" + id + "/", "--parent-window=0"}, true},
		{[]string{"chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/"}, false},
		{[]string{"/x/" + HostName + ".json", GeckoID}, true},
		{[]string{"/x/m.json", "other@x"}, false},
		{[]string{"/x/m.json", GeckoID}, false},
		{[]string{"--parent-window=0"}, false},
		{nil, false},
	} {
		if got := CallerAllowed(c.args); got != c.want {
			t.Errorf("CallerAllowed(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

// fakeCap answers every call from fields the test sets.
type fakeCap struct {
	err    error
	pages  []daemon.CapturePageParams
	result daemon.CaptureResult
	items  []daemon.CaptureItem
	got    []daemon.CaptureParams
	closed bool
}

func (f *fakeCap) CaptureAdd(_ context.Context, p daemon.CaptureParams) (daemon.CaptureResult, error) {
	f.got = append(f.got, p)
	return f.result, f.err
}
func (f *fakeCap) CapturePage(_ context.Context, p daemon.CapturePageParams) (daemon.CaptureResult, error) {
	f.pages = append(f.pages, p)
	return f.result, f.err
}
func (f *fakeCap) CaptureStart(context.Context, string) (daemon.CaptureItem, error) {
	return f.result.Item, f.err
}
func (f *fakeCap) CaptureUndo(context.Context, string) error { return f.err }
func (f *fakeCap) CaptureStatus(context.Context, []string) ([]daemon.CaptureItem, error) {
	return f.items, f.err
}
func (f *fakeCap) Close() error { f.closed = true; return nil }

// serve feeds msgs to Serve and returns the replies.
func serve(t *testing.T, f *fakeCap, dials *int, log *slog.Logger, msgs ...any) []Reply {
	t.Helper()
	var in bytes.Buffer
	for _, m := range msgs {
		in.Write(frame(t, m))
	}
	var out bytes.Buffer
	dial := func(context.Context) (Capturer, error) {
		if dials != nil {
			*dials++
		}
		return f, nil
	}
	if err := Serve(context.Background(), &in, &out, dial, "0.2.0", log); err != nil {
		t.Fatal(err)
	}
	var rs []Reply
	for {
		b, err := ReadMessage(&out)
		if err != nil {
			break
		}
		var r Reply
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatal(err)
		}
		rs = append(rs, r)
	}
	return rs
}

func req(typ string, extra map[string]any) map[string]any {
	m := map[string]any{"type": typ, "protocol": 1, "version": "0.2.0"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func capReq(cookie string) map[string]any {
	return req("capture", map[string]any{"capture": map[string]any{"url": "https://x.test/f.iso", "browser": "chromium", "cookie": cookie}})
}

func TestServeHelloNoDial(t *testing.T) {
	dials := 0
	rs := serve(t, &fakeCap{}, &dials, nil, req("hello", nil))
	if len(rs) != 1 || !rs[0].OK || rs[0].Protocol != 1 || rs[0].Version != "0.2.0" || dials != 0 {
		t.Fatalf("replies %+v, dials %d", rs, dials)
	}
}

func TestServeProtocolMismatch(t *testing.T) {
	r2 := req("hello", nil)
	r2["protocol"] = 2
	r0 := req("hello", nil)
	delete(r0, "protocol")
	rs := serve(t, &fakeCap{}, nil, nil, r2, r0)
	if len(rs) != 2 {
		t.Fatal(rs)
	}
	for _, r := range rs {
		if r.OK || r.Error.Code != ErrProtocol || r.Protocol != 1 {
			t.Fatalf("reply %+v", r)
		}
	}
	if !strings.Contains(rs[0].Error.Text, "update lazyaria") || !strings.Contains(rs[1].Error.Text, "restart") {
		t.Errorf("texts: %q / %q", rs[0].Error.Text, rs[1].Error.Text)
	}
}

func TestServeErrorMapping(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		code string
	}{
		{"bad request", &daemon.BadRequestError{Err: errors.New("url: bad")}, ErrBadRequest},
		{"invalid params", jrpc2.Errorf(jrpc2.InvalidParams, "nope"), ErrBadRequest},
		{"no space", &daemon.NoSpaceError{Dir: "/d", Need: 10, Free: 1}, ErrNoSpace},
		{"gone", daemon.ErrCaptureGone, ErrGone},
		{"finished", daemon.ErrCaptureFinished, ErrFinished},
		{"forbidden", ipc.ErrForbidden, ErrInternal},
		{"method not found", jrpc2.Errorf(jrpc2.MethodNotFound, "no"), ErrDaemonOld},
		{"protocol mismatch", &ipc.ErrProtocolMismatch{DaemonVersion: "9", Protocol: 9}, ErrDaemonOld},
		{"unreachable", fmt.Errorf("%w (dial: refused)", ipc.ErrUnreachable), ErrUnreachable},
		{"auto start off", fmt.Errorf("%w: %w", ipc.ErrUnreachable, ErrAutoStartOff), ErrUnreachable},
		{"cut off", ipc.ErrCutOff, ErrInternal},
		{"other", errors.New("boom"), ErrInternal},
	} {
		t.Run(c.name, func(t *testing.T) {
			rs := serve(t, &fakeCap{err: c.err}, nil, nil, capReq(""))
			if len(rs) != 1 || rs[0].OK || rs[0].Error.Code != c.code {
				t.Fatalf("reply %+v", rs)
			}
			text := rs[0].Error.Text
			if !strings.HasSuffix(text, ".") || strings.Count(text, " ") < 3 {
				t.Errorf("text is not a sentence: %q", text)
			}
		})
	}
	if rs := serve(t, &fakeCap{err: fmt.Errorf("%w: %w", ipc.ErrUnreachable, ErrAutoStartOff)}, nil, nil, capReq("")); !strings.Contains(rs[0].Error.Text, "daemon.auto_start is off; start it with `lazyaria daemon`.") {
		t.Errorf("auto start text: %q", rs[0].Error.Text)
	}
}

func TestServeSuccessShapes(t *testing.T) {
	item := daemon.CaptureItem{Token: "t", Num: 14, Name: "f.iso", State: "queued", Label: "queued", Total: 5}
	f := &fakeCap{result: daemon.CaptureResult{Outcome: daemon.OutcomeStarted, Item: item}, items: []daemon.CaptureItem{item}}
	rs := serve(t, f, nil, nil, capReq(""), req("start", map[string]any{"token": "t"}), req("undo", map[string]any{"token": "t"}), req("status", map[string]any{"tokens": []string{"t"}}))
	if len(rs) != 4 {
		t.Fatal(rs)
	}
	if rs[0].Outcome != "started" || rs[0].Item.Token != "t" || rs[1].Item.Num != 14 || rs[2].Item != nil || len(rs[3].Items) != 1 {
		t.Errorf("replies %+v", rs)
	}
	if !f.closed {
		t.Error("the daemon connection was not closed")
	}
}

func TestServeUnknownField(t *testing.T) {
	m := capReq("")
	m["evil"] = 1
	rs := serve(t, &fakeCap{}, nil, nil, m, req("frobnicate", nil))
	if rs[0].OK || rs[0].Error.Code != ErrBadRequest || rs[1].Error.Code != ErrBadRequest {
		t.Fatalf("replies %+v", rs)
	}
	m = capReq("")
	m["capture"].(map[string]any)["dir"] = "/"
	if rs := serve(t, &fakeCap{}, nil, nil, m); rs[0].Error.Code != ErrBadRequest {
		t.Fatalf("an unknown capture field was accepted: %+v", rs)
	}
}

func TestServeDialsOnce(t *testing.T) {
	dials := 0
	serve(t, &fakeCap{}, &dials, nil, capReq(""), capReq(""))
	if dials != 1 {
		t.Fatalf("%d dials, want 1", dials)
	}
}

func TestServeOversizeInput(t *testing.T) {
	in := bytes.NewReader(binary.NativeEndian.AppendUint32(nil, MaxMessage+1))
	var out bytes.Buffer
	err := Serve(context.Background(), in, &out, nil, "0.2.0", nil)
	if err == nil {
		t.Fatal("no error")
	}
	b, rerr := ReadMessage(&out)
	if rerr != nil || !strings.Contains(string(b), ErrBadRequest) {
		t.Fatalf("reply %q, %v", b, rerr)
	}
}

func TestNMHostLogsNoCookie(t *testing.T) {
	const secret = "SECRET-COOKIE-4d1f"
	f := &fakeCap{err: fmt.Errorf("the daemon said no for sid=%s while adding", secret)}
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	rs := serve(t, f, nil, log, capReq("sid="+secret+"; theme=dark"))
	if len(rs) != 1 || rs[0].OK {
		t.Fatal(rs)
	}
	if strings.Contains(rs[0].Error.Text, secret) {
		t.Errorf("reply text leaks the cookie: %q", rs[0].Error.Text)
	}
	// The log gets the error through the same scrub the daemon's logger has;
	// here a plain handler is used, so what the host passes it must be clean.
	if strings.Contains(logBuf.String(), secret) {
		t.Errorf("log leaks the cookie: %s", logBuf.String())
	}
}
