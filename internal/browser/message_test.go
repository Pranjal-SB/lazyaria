package browser

import (
	"encoding/json"
	"testing"
)

func TestReplyJSONShape(t *testing.T) {
	r := Reply{Protocol: 1, Version: "0.2.0", Error: &ReplyError{Code: ErrGone, Text: "t"}}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":false,"protocol":1,"version":"0.2.0","error":{"code":"gone","text":"t"}}`
	if string(b) != want {
		t.Errorf("got %s", b)
	}
}
