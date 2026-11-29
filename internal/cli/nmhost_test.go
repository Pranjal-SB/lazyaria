package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

func TestNMHostRejectsOrigin(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{{}, {"chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/"}, {"https://evil.test/"}} {
		var in bytes.Buffer
		browser.WriteMessage(&in, map[string]any{"type": "hello", "protocol": 1, "version": "0"})
		code, out, errOut := run(t, NMHost, in.String(), args...)
		if code != 1 || out != "" || errOut == "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	if code, _, _ := run(t, NMHost, "", "-h"); code != 0 {
		t.Errorf("-h exit %d", code)
	}
}

func TestNMHostHello(t *testing.T) {
	isolate(t)
	var in bytes.Buffer
	browser.WriteMessage(&in, map[string]any{"type": "hello", "protocol": 1, "version": "0"})
	code, out, errOut := run(t, NMHost, in.String(), "chrome-extension://"+browser.ChromiumID()+"/")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	b, err := browser.ReadMessage(bytes.NewReader([]byte(out)))
	var r browser.Reply
	if err != nil || json.Unmarshal(b, &r) != nil || !r.OK || r.Protocol != 1 {
		t.Fatalf("reply %q: %v", b, err)
	}
}

// A config typo must not drop the host: hello still works and a capture
// gets a reply that names the config.
func TestNMHostConfigError(t *testing.T) {
	p := isolate(t)
	if err := os.MkdirAll(filepath.Dir(p.ConfigFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ConfigFile, []byte("not [valid toml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var in bytes.Buffer
	browser.WriteMessage(&in, map[string]any{"type": "hello", "protocol": 1, "version": "0"})
	browser.WriteMessage(&in, map[string]any{"type": "status", "protocol": 1, "version": "0", "tokens": []string{"t"}})
	code, out, errOut := run(t, NMHost, in.String(), "chrome-extension://"+browser.ChromiumID()+"/")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	r := bytes.NewReader([]byte(out))
	a, _ := browser.ReadMessage(r)
	b, _ := browser.ReadMessage(r)
	if !strings.Contains(string(a), `"ok":true`) || !strings.Contains(string(b), "internal") || !strings.Contains(string(b), "config") {
		t.Fatalf("replies %s / %s", a, b)
	}
}
