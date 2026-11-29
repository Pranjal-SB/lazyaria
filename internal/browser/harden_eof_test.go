package browser

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

// A frame that is a full header and then the end of the stream is a cut
// message, not a clean close.
func TestReadMessageHeaderThenEOF(t *testing.T) {
	r := bytes.NewReader(binary.NativeEndian.AppendUint32(nil, 5))
	if _, err := ReadMessage(r); !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF only", err)
	}
	var out bytes.Buffer
	in := bytes.NewReader(binary.NativeEndian.AppendUint32(nil, 5))
	if err := Serve(context.Background(), in, &out, nil, "0.2.0", nil); err == nil {
		t.Fatal("Serve took a cut message as a clean close")
	}
}
