package daemon

import (
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestClassifyTLS(t *testing.T) {
	f := classify(1, 0, "SSL/TLS handshake failure: `issuer is not known'.", true)
	if f.kind != "tls" || f.retry != "" {
		t.Fatalf("got %+v, want kind tls and manual retry", f)
	}
}

func TestSetErrTLSHint(t *testing.T) {
	var x store.Job
	setErr(&x, "tls", engine.EngineStatus{ErrorCode: 1, ErrorMsg: "SSL/TLS handshake failure"})
	msg := *x.ErrorMsg
	for _, want := range []string{"The server's certificate could not be checked.", "missing part of its certificate chain"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
}
