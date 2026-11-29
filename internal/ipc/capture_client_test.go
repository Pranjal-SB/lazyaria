package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/creachadair/jrpc2"
	"github.com/creachadair/jrpc2/handler"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

func TestCaptureErrorsRoundTrip(t *testing.T) {
	forbidden := jrpc2.Errorf(CodeForbidden, "%s", ErrForbidden)
	for _, c := range []struct {
		name     string
		err      error
		sentinel error
	}{
		{"gone", daemon.ErrCaptureGone, daemon.ErrCaptureGone},
		{"finished", daemon.ErrCaptureFinished, daemon.ErrCaptureFinished},
		{"forbidden", forbidden, ErrForbidden},
	} {
		got := fromWire(toWire(c.err))
		if !errors.Is(got, c.sentinel) {
			t.Errorf("%s: errors.Is lost: %v", c.name, got)
		}
		if _, ok := errors.AsType[*jrpc2.Error](got); !ok {
			t.Errorf("%s: JSON-RPC error not reachable", c.name)
		}
	}
	var e *jrpc2.Error
	if !errors.As(toWire(daemon.ErrCaptureGone), &e) || e.Code != CodeCaptureGone {
		t.Errorf("gone code = %v", e)
	}
	if !errors.As(toWire(daemon.ErrCaptureFinished), &e) || e.Code != CodeCaptureFinished {
		t.Errorf("finished code = %v", e)
	}
	if !errors.As(toWire(ErrForbidden), &e) || e.Code != CodeForbidden {
		t.Errorf("forbidden code = %v", e)
	}
}

func TestHelloSendsRole(t *testing.T) {
	f := newFake()
	c, _ := serve(t, f)
	c.Role = RoleCapture
	if _, _, err := c.Hello(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	c.Role = ""
	if _, _, err := c.Hello(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.hellos) != 2 || f.hellos[0].Role != RoleCapture || f.hellos[1].Role != "" {
		t.Fatalf("hellos = %+v", f.hellos)
	}
	b, _ := json.Marshal(f.hellos[1])
	if strings.Contains(string(b), `"role"`) {
		t.Errorf("role key sent without a role: %s", b)
	}
}

func TestCaptureParamsStrict(t *testing.T) {
	raw := []byte(`{"url":"x","browser":"c","dir":"/"}`)
	reqs, err := jrpc2.ParseRequests([]byte(`{"jsonrpc":"2.0","id":1,"method":"m","params":` + string(raw) + `}`))
	if err != nil {
		t.Fatal(err)
	}
	// handler.New alone ignores unknown fields, so the capture handlers
	// must be built with SetStrict(true), for value and pointer alike.
	for name, fn := range map[string]any{
		"value":   func(context.Context, daemon.CaptureParams) (int, error) { return 0, nil },
		"pointer": func(context.Context, *daemon.CaptureParams) (int, error) { return 0, nil },
	} {
		fi, err := handler.Check(fn)
		if err != nil {
			t.Fatal(err)
		}
		_, err = fi.SetStrict(true).Wrap()(context.Background(), reqs[0].ToRequest())
		if code := jrpc2.ErrorCode(err); code != jrpc2.InvalidParams {
			t.Errorf("%s: err = %v, code %v, want -32602", name, err, code)
		}
	}
}
