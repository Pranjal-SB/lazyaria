package update

import (
	"encoding/json"
	"errors"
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

	if err := Installed(state, receipt, "0.0.9", "0.1.0", 3); err != nil {
		t.Fatal(err)
	}
	if r, _ := readReceipt(receipt); r.Version != "0.1.0" || r.Source != "script" {
		t.Errorf("receipt after install: %+v", r)
	}
	Started(state, "0.0.9")
	for i := range maxStarts {
		if CrashLooping(state, "0.1.0") {
			t.Fatalf("crash-looping after %d starts", i)
		}
		Started(state, "0.1.0")
	}
	if CrashLooping(state, "0.0.9") {
		t.Error("another version's starts count")
	}
	if !CrashLooping(state, "0.1.0") {
		t.Fatal("not crash-looping after maxStarts starts")
	}
	bad, err := Rollback(state, receipt, exe, 3)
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
	if bad, err := Rollback(state, receipt, exe, 3); bad != "" || err != nil {
		t.Errorf("second rollback = %q, %v", bad, err)
	}
}

// Checking alone never counts a start: a daemon that loses the lock race
// to another one checks but never gets to Started.
func TestCrashLoopingOnlyReads(t *testing.T) {
	state := StatePath(t.TempDir())
	Installed(state, "", "0.1.0", "0.2.0", -1)
	for range 5 {
		if CrashLooping(state, "0.2.0") {
			t.Fatal("checking counted as starting")
		}
	}
	if s := LoadState(state); s.Pending.Starts != 0 {
		t.Fatalf("starts = %d after checks only", s.Pending.Starts)
	}
}

// A new version that raised the database schema stays: the old binary
// would refuse the database and never start.
func TestRollbackKeepsNewerSchema(t *testing.T) {
	exe := installed(t)
	os.WriteFile(OldPath(exe), []byte(versionScript("0.0.9")), 0o755)
	state := StatePath(t.TempDir())
	Installed(state, "", "0.0.9", "0.1.0", 3)
	bad, err := Rollback(state, "", exe, 4)
	if !errors.Is(err, ErrSchemaMoved) || bad != "0.1.0" {
		t.Fatalf("Rollback = %q, %v; want ErrSchemaMoved", bad, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != versionScript("0.1.0") {
		t.Errorf("the binary was replaced: %q", b)
	}
	if s := LoadState(state); s.IsBad("0.1.0") || s.Pending != nil {
		t.Errorf("state: %+v; want not bad and no longer watched", s)
	}
	// Unknown schemas do not block a rollback.
	Installed(state, "", "0.0.9", "0.1.0", -1)
	if _, err := Rollback(state, "", exe, 4); err != nil {
		t.Fatal(err)
	}
}

// Through the laria link, a rollback restores the binary and keeps the link.
func TestRollbackThroughSymlink(t *testing.T) {
	exe := installed(t)
	os.WriteFile(OldPath(exe), []byte(versionScript("0.0.9")), 0o755)
	link := filepath.Join(filepath.Dir(exe), "laria")
	os.Symlink("lazyaria", link)
	state := StatePath(t.TempDir())
	Installed(state, "", "0.0.9", "0.1.0", -1)
	if _, err := Rollback(state, "", link, -1); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(link); err != nil || to != "lazyaria" {
		t.Errorf("link is %q, %v", to, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != versionScript("0.0.9") {
		t.Errorf("exe after rollback: %q", b)
	}
}

func TestSettle(t *testing.T) {
	state := StatePath(t.TempDir())
	Installed(state, "", "0.1.0", "0.2.0", -1)
	Started(state, "0.2.0")
	if !IsPending(state, "0.2.0") {
		t.Fatal("not pending after install")
	}
	Settle(state, "0.2.0")
	if IsPending(state, "0.2.0") {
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
