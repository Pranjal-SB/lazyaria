package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pranjal-SB/lazyaria/internal/config"
	"strings"
	"testing"

	"github.com/creachadair/jrpc2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

func TestCaptureRoleForbidsOtherMethods(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	c.Role = RoleCapture
	ctx := context.Background()
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"jobs.add":      func() error { _, e := c.Add(ctx, daemon.AddParams{URIs: []string{"http://x/y"}}); return e }(),
		"jobs.remove":   func() error { _, _, e := c.Remove(ctx, []string{"a"}, true); return e }(),
		"config.set":    c.ConfigSet(ctx, "downloads.dir", "/"),
		"jobs.snapshot": func() error { _, e := c.List(ctx, false, 0); return e }(),
	} {
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: err = %v, want forbidden", name, err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.jobs) != 0 || len(f.filters) != 0 {
		t.Fatalf("a forbidden call reached the handler: %d jobs, %d snapshots", len(f.jobs), len(f.filters))
	}
}

func TestCaptureMethodsNeedRole(t *testing.T) {
	c := &conn{}
	if c.allowed("capture.add") || !c.allowed("jobs.add") || !c.allowed("hello") {
		t.Fatal("a plain connection must reach everything but capture.*")
	}
	c.capture.Store(true)
	if !c.allowed("capture.add") || c.allowed("jobs.add") || !c.allowed("hello") {
		t.Fatal("a capture connection reaches only hello and capture.*")
	}
}

func TestRoleLatches(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	ctx := context.Background()
	c.Role = RoleCapture
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	c.Role = ""
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Add(ctx, daemon.AddParams{URIs: []string{"http://x/y"}}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("a role-less hello dropped the capture role: %v", err)
	}
}

func TestUnknownRoleRejected(t *testing.T) {
	c, _ := serve(t, newFake())
	c.Role = "admin"
	_, _, err := c.Hello(context.Background(), false)
	var e *jrpc2.Error
	if !errors.As(err, &e) || e.Code != jrpc2.InvalidParams {
		t.Fatalf("err = %v, want InvalidParams", err)
	}
}

func dialCapture(t *testing.T, p config.Paths) *Client {
	t.Helper()
	c, err := Dial(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.Role = RoleCapture
	if _, _, err := c.Hello(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	return c
}

// The unknown-field check must hold on the real capture.add handler: jrpc2
// ignores unknown fields unless the handler is built strict.
func TestCaptureUnknownFieldRejected(t *testing.T) {
	f := newFake()
	_, p := serve(t, f)
	c := dialCapture(t, p)
	err := c.call(context.Background(), "capture.add", map[string]any{"url": "https://h/f", "browser": "chromium", "dir": "/"}, nil)
	var e *jrpc2.Error
	if !errors.As(err, &e) || e.Code != jrpc2.InvalidParams {
		t.Fatalf("err = %v, want InvalidParams", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.captures) != 0 {
		t.Fatal("the handler ran")
	}
}

func TestCapturePageRole(t *testing.T) {
	c := &conn{}
	if c.allowed("capture.page") || !c.allowed("jobs.add") {
		t.Fatal("a plain connection must not reach capture.page")
	}
	c.capture.Store(true)
	if !c.allowed("capture.page") || c.allowed("jobs.add") || c.allowed("jobs.refresh_uri") || c.allowed("jobs.snapshot") {
		t.Fatal("a capture connection reaches capture.page, never jobs.*")
	}
}

func TestCapturePageOverSocket(t *testing.T) {
	f := newFake()
	_, p := serve(t, f)
	c := dialCapture(t, p)
	ctx := context.Background()
	in := daemon.CapturePageParams{
		URL: "https://h/again", UserAgent: "UA", Browser: "chromium",
		Cookies: []daemon.CaptureCookie{{Name: "sid", Value: "v", Domain: ".h", Path: "/", Secure: true, HTTPOnly: true, Expires: 1893456000.5}},
	}
	res, err := c.CapturePage(ctx, in)
	if err != nil || !res.Refreshed || res.Item.Token != "tok" {
		t.Fatalf("res %+v err %v", res, err)
	}
	f.mu.Lock()
	got := f.pages
	f.mu.Unlock()
	if len(got) != 1 || len(got[0].Cookies) != 1 || got[0].Cookies[0] != in.Cookies[0] || got[0].UserAgent != "UA" {
		t.Fatalf("handler saw %+v", got)
	}
	// jobs.* stays denied on the same connection.
	if _, err := c.Add(ctx, daemon.AddParams{URIs: []string{"https://h/f"}}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("jobs.add on a capture connection: %v", err)
	}
	// A plain connection may not call it.
	plain, err := Dial(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	if _, err := plain.CapturePage(ctx, in); !errors.Is(err, ErrForbidden) {
		t.Fatalf("plain connection: %v", err)
	}
}

// The page can never choose these, so the strict decode must refuse them.
func TestCapturePageUnknownFieldRejected(t *testing.T) {
	for _, k := range []string{"dir", "options", "force", "start_paused"} {
		f := newFake()
		_, p := serve(t, f)
		c := dialCapture(t, p)
		err := c.call(context.Background(), "capture.page", map[string]any{"url": "https://h/v", "browser": "chromium", k: "x"}, nil)
		var e *jrpc2.Error
		if !errors.As(err, &e) || e.Code != jrpc2.InvalidParams {
			t.Fatalf("%s: err = %v, want InvalidParams", k, err)
		}
		f.mu.Lock()
		n := len(f.pages)
		f.mu.Unlock()
		if n != 0 {
			t.Fatalf("%s: the handler ran", k)
		}
	}
}

func TestCaptureRepliesRedacted(t *testing.T) {
	f := newFake()
	watcher, p := serve(t, f)
	ctx := context.Background()
	evs, _, err := watcher.Subscribe(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	c := dialCapture(t, p)
	res, err := c.CaptureAdd(ctx, daemon.CaptureParams{URL: "https://h/f", Cookie: "sid=SECRET-COOKIE-4d1f", Browser: "chromium"})
	if err != nil {
		t.Fatal(err)
	}
	ev := <-evs
	b, _ := json.Marshal([]any{res, ev})
	if strings.Contains(string(b), "SECRET-COOKIE-4d1f") {
		t.Fatalf("a cookie crossed the wire: %s", b)
	}
	if ev.Job.Options["header"] != "***" {
		t.Fatalf("event header = %q", ev.Job.Options["header"])
	}
}

func TestCaptureMethodsOverSocket(t *testing.T) {
	f := newFake()
	_, p := serve(t, f)
	c := dialCapture(t, p)
	ctx := context.Background()
	tok := strings.Repeat("ab", 16)
	if it, err := c.CaptureStart(ctx, tok); err != nil || it.Token != tok {
		t.Fatalf("start: %+v %v", it, err)
	}
	if err := c.CaptureUndo(ctx, "gone"); !errors.Is(err, daemon.ErrCaptureGone) {
		t.Fatalf("undo: %v", err)
	}
	if err := c.CaptureUndo(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if its, err := c.CaptureStatus(ctx, []string{tok}); err != nil || len(its) != 1 {
		t.Fatalf("status: %+v %v", its, err)
	}
	// A plain connection may not.
	plain, err := Dial(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	if _, err := plain.CaptureStatus(ctx, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("plain connection: %v", err)
	}
}

func TestCaptureRoleNeedsFirstCall(t *testing.T) {
	c := &conn{}
	if !c.allowed("jobs.remove") || c.setCapture() {
		t.Fatal("a capture role was accepted after another call had been let through")
	}
	if !c.allowed("jobs.remove") {
		t.Fatal("the refused hello must not lock the connection")
	}
	c = &conn{}
	if !c.setCapture() || c.allowed("jobs.remove") || !c.allowed("capture.add") {
		t.Fatal("a capture connection reaches only capture.*")
	}
}

func TestSubscribeBeforeCaptureRoleRefused(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	ctx := context.Background()
	if _, _, err := c.Subscribe(ctx, false); err != nil {
		t.Fatal(err)
	}
	c.Role = RoleCapture
	if _, _, err := c.Hello(ctx, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestNoBuiltinRPCMethods(t *testing.T) {
	c, _ := serve(t, newFake())
	err := c.call(context.Background(), "rpc.serverInfo", nil, nil)
	var e *jrpc2.Error
	if !errors.As(err, &e) || e.Code != jrpc2.MethodNotFound {
		t.Fatalf("err = %v, want method not found", err)
	}
}

func TestCaptureRoleCannotSetSeed(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	c.Role = RoleCapture
	ctx := context.Background()
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	r := 1.0
	if err := c.SetSeedLimits(ctx, []string{"a"}, &r, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestCaptureRoleCannotStop(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	c.Role = RoleCapture
	ctx := context.Background()
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(ctx); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stops != 0 {
		t.Fatalf("a forbidden stop reached the handler: %d", f.stops)
	}
}

func TestCaptureRoleCannotSetFirstLast(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	c.Role = RoleCapture
	ctx := context.Background()
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := c.SetFirstLast(ctx, []string{"a"}, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestCaptureRoleCannotMove(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	c.Role = RoleCapture
	ctx := context.Background()
	if _, _, err := c.Hello(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Move(ctx, []string{"a"}, "top"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}
