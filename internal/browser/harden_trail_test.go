package browser

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
)

func TestServeTrailingGarbage(t *testing.T) {
	good := `{"type":"hello","protocol":1}`
	for _, tail := range []string{`]`, `}`, ` {"type":"hello"}`, `x`} {
		var in bytes.Buffer
		in.Write(binary.NativeEndian.AppendUint32(nil, uint32(len(good+tail))))
		in.WriteString(good + tail)
		var out bytes.Buffer
		if err := Serve(context.Background(), &in, &out, nil, "0.2.0", nil); err != nil {
			t.Fatal(err)
		}
		b, _ := ReadMessage(&out)
		if !strings.Contains(string(b), ErrBadRequest) {
			t.Errorf("tail %q accepted: %s", tail, b)
		}
	}
}
