package browser

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// MaxMessage is the largest native message either side may send.
const MaxMessage = 1 << 20

// ReadMessage reads one native message: a native-endian 4-byte length and
// that many bytes. It returns io.EOF when the stream ended between messages,
// and refuses an oversize one before reading its body.
func ReadMessage(r io.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err // io.EOF only when no byte was read
	}
	n := binary.NativeEndian.Uint32(hdr[:])
	if n > MaxMessage {
		return nil, fmt.Errorf("message of %d bytes is over the %d byte limit", n, MaxMessage)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		if err == io.EOF { // a header with no body is a cut message, not a clean close
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("short message: %w", err)
	}
	return buf, nil
}

// WriteMessage sends v as one native message: the length, then the body.
func WriteMessage(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > MaxMessage {
		return errors.New("reply is over the native message limit")
	}
	_, err = w.Write(binary.NativeEndian.AppendUint32(nil, uint32(len(b))))
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// CallerAllowed says whether the browser started the host for our
// extension. Chromium passes the extension's origin; Firefox and Zen pass
// the manifest path and the add-on id. Anything else, such as a person or
// another program running the host, is refused.
func CallerAllowed(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if strings.HasPrefix(args[0], "chrome-extension://") {
		return args[0] == "chrome-extension://"+ChromiumID()+"/"
	}
	return len(args) == 2 && args[1] == GeckoID && filepath.Base(args[0]) == HostName+".json"
}
