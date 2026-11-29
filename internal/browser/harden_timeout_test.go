package browser

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

func shortTimeout(t *testing.T) {
	old := callTimeout
	callTimeout = 50 * time.Millisecond
	t.Cleanup(func() { callTimeout = old })
}

func TestServeDialTimeout(t *testing.T) {
	shortTimeout(t)
	var in, out bytes.Buffer
	in.Write(frame(t, capReq("")))
	dial := func(ctx context.Context) (Capturer, error) { <-ctx.Done(); return nil, ctx.Err() }
	if err := Serve(context.Background(), &in, &out, dial, "0.2.0", nil); err != nil {
		t.Fatal(err)
	}
	b, _ := ReadMessage(&out)
	if !strings.Contains(string(b), ErrUnreachable) || !strings.Contains(string(b), "laria doctor") {
		t.Fatalf("reply %s", b)
	}
}

// slowCap never answers a capture.add until its context ends.
type slowCap struct{ fakeCap }

func (s *slowCap) CaptureAdd(ctx context.Context, _ daemon.CaptureParams) (daemon.CaptureResult, error) {
	<-ctx.Done()
	return daemon.CaptureResult{}, ctx.Err()
}

func TestServeCallTimeout(t *testing.T) {
	shortTimeout(t)
	for _, c := range []struct{ typ, code, text string }{
		{"capture", ErrInternal, "laria list"},
		{"status", ErrUnreachable, "laria doctor"},
	} {
		var in, out bytes.Buffer
		m := capReq("")
		if c.typ == "status" {
			m = req("status", map[string]any{"tokens": []string{"t"}})
		}
		in.Write(frame(t, m))
		s := &slowCap{}
		dial := func(context.Context) (Capturer, error) { return s, nil }
		if c.typ == "status" {
			dial = func(context.Context) (Capturer, error) { return &slowStatus{}, nil }
		}
		if err := Serve(context.Background(), &in, &out, dial, "0.2.0", nil); err != nil {
			t.Fatal(err)
		}
		b, _ := ReadMessage(&out)
		if !strings.Contains(string(b), c.code) || !strings.Contains(string(b), c.text) {
			t.Errorf("%s: reply %s", c.typ, b)
		}
	}
}

type slowStatus struct{ fakeCap }

func (s *slowStatus) CaptureStatus(ctx context.Context, _ []string) ([]daemon.CaptureItem, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}
