package browser

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestServeConfigError(t *testing.T) {
	var in, out bytes.Buffer
	in.Write(frame(t, req("hello", nil)))
	in.Write(frame(t, capReq("")))
	dial := func(context.Context) (Capturer, error) {
		return nil, &ConfigError{errors.New("config.toml: line 3: bad")}
	}
	if err := Serve(context.Background(), &in, &out, dial, "0.2.0", nil); err != nil {
		t.Fatal(err)
	}
	a, _ := ReadMessage(&out)
	b, _ := ReadMessage(&out)
	if !strings.Contains(string(a), `"ok":true`) || !strings.Contains(string(b), ErrInternal) ||
		!strings.Contains(string(b), "line 3") || !strings.Contains(string(b), "laria config path") {
		t.Fatalf("replies %s / %s", a, b)
	}
}
