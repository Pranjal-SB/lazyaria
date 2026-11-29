package browser

import (
	"encoding/json"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

func TestReplyJSONShape(t *testing.T) {
	r := Reply{Protocol: 1, Version: "0.2.0", Error: &ReplyError{Code: ErrGone, Text: "t"}}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":false,"protocol":1,"version":"0.2.0","items":[],"error":{"code":"gone","text":"t"}}`
	if string(b) != want {
		t.Errorf("got %s", b)
	}
}

func TestReplyEmptyItemsIsArray(t *testing.T) {
	b, err := json.Marshal(Reply{OK: true, Protocol: 1, Version: "0.2.0", Items: []daemon.CaptureItem{}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"protocol":1,"version":"0.2.0","items":[]}`
	if string(b) != want {
		t.Errorf("got %s", b)
	}
}
