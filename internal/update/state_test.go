package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCrashLoopRollsBack(t *testing.T) {
	exe := installed(t)
	os.WriteFile(OldPath(exe), []byte(versionScript("0.0.9")), 0o755)
	dir := t.TempDir()
	state, receipt := StatePath(dir), filepath.Join(dir, "install.json")
	os.WriteFile(receipt, []byte(`{"source":"script","path":"x","version":"0.0.9"}`), 0o644)

	if err := Installed(state, receipt, "0.0.9", "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if r, _ := readReceipt(receipt); r.Version != "0.1.0" || r.Source != "script" {
		t.Errorf("receipt after install: %+v", r)
	}
	if Started(state, "0.0.9") {
		t.Error("another version's start counts")
	}
	for i := range maxStarts {
		if Started(state, "0.1.0") {
			t.Fatalf("start %d asks for a rollback", i+1)
		}
	}
	if !Started(state, "0.1.0") {
		t.Fatal("no rollback after a crash loop")
	}
	bad, err := Rollback(state, receipt, exe)
	if err != nil || bad != "0.1.0" {
		t.Fatalf("Rollback = %q, %v", bad, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != versionScript("0.0.9") {
		t.Errorf("exe after rollback: %q", b)
	}
	s := LoadState(state)
	if !s.IsBad("0.1.0") || s.Pending != nil || s.Installed != "" {
		t.Errorf("state after rollback: %+v", s)
	}
	if r, _ := readReceipt(receipt); r.Version != "0.0.9" {
		t.Errorf("receipt after rollback: %+v", r)
	}
	if bad, err := Rollback(state, receipt, exe); bad != "" || err != nil {
		t.Errorf("second rollback = %q, %v", bad, err)
	}
}

func TestSettle(t *testing.T) {
	state := StatePath(t.TempDir())
	Installed(state, "", "0.1.0", "0.2.0")
	Started(state, "0.2.0")
	if !IsPending(state, "0.2.0") {
		t.Fatal("not pending after install")
	}
	Settle(state, "0.2.0")
	if IsPending(state, "0.2.0") || Started(state, "0.2.0") {
		t.Fatal("still watched after settling")
	}
	var raw map[string]any
	b, _ := os.ReadFile(state)
	json.Unmarshal(b, &raw)
	if raw["installed"] != "0.2.0" {
		t.Errorf("state file: %s", b)
	}
}

func TestFirstRunOf(t *testing.T) {
	p := filepath.Join(t.TempDir(), "seen")
	if got := FirstRunOf(p, "0.1.0"); got != "" {
		t.Errorf("first ever run: %q", got)
	}
	if got := FirstRunOf(p, "0.1.0"); got != "" {
		t.Errorf("same version again: %q", got)
	}
	if got := FirstRunOf(p, "0.2.0"); got != "0.1.0" {
		t.Errorf("after an update: %q", got)
	}
	if got := FirstRunOf(p, "0.2.0"); got != "" {
		t.Errorf("second run after an update: %q", got)
	}
}
