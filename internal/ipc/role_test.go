package ipc

import (
	"context"
	"errors"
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
