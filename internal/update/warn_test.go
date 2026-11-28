package update

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

// The daemon builds a client on every status call; a refused override is
// worth one warning, not one per call.
func TestRefusedBaseWarnsOnce(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)
	warnBase = sync.Once{} // other tests may have used it up
	t.Setenv(BaseEnv, "http://example.com")
	for range 3 {
		New()
	}
	if n := strings.Count(buf.String(), "ignoring "+BaseEnv); n != 1 {
		t.Fatalf("%d warnings, want 1:\n%s", n, buf.String())
	}
}
