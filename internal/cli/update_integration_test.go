//go:build linux

package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/testutil"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// ownBinary gives e a copy of the test build, with old as lazyaria.old,
// and records the running version ("dev") as just installed by lazyaria.
func ownBinary(t *testing.T, e *env, old []byte) {
	t.Helper()
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	e.bin = filepath.Join(e.root, "lazyaria")
	os.WriteFile(e.bin, b, 0o755)
	os.WriteFile(update.OldPath(e.bin), old, 0o755)
	os.MkdirAll(e.p.StateDir, 0o700)
	if err := update.Installed(update.StatePath(e.p.StateDir), "", "0.0.9", "dev", -1); err != nil {
		t.Fatal(err)
	}
}

// Daemons that lose the lock race to a running one are not starts of the
// new version: many of them must not roll a good version back.
func TestLockLosersDoNotCountAsStarts(t *testing.T) {
	testutil.RequireAria2(t)
	e := newEnv(t, "")
	ownBinary(t, e, []byte("#!/bin/sh\necho old\n"))
	update.Settle(update.StatePath(e.p.StateDir), "dev")
	e.start()
	update.Installed(update.StatePath(e.p.StateDir), "", "0.0.9", "dev", -1)
	for i := range 4 {
		if out, err := e.cmd("daemon").CombinedOutput(); err != nil {
			t.Fatalf("losing daemon %d: %v: %s", i, err, out)
		}
	}
	s := update.LoadState(update.StatePath(e.p.StateDir))
	if s.IsBad("dev") || s.Pending == nil || s.Pending.Starts != 0 {
		t.Fatalf("state after daemons that lost the race: %+v, pending %+v", s, s.Pending)
	}
	if b, _ := os.ReadFile(e.bin); string(b) == "#!/bin/sh\necho old\n" {
		t.Fatal("the binary was rolled back")
	}
}

// A daemon that takes the lock and then fails counts one start. One failure
// does not roll back; the third start after two failures does, and runs
// the previous binary.
func TestStartFailuresRollBackOnTheThird(t *testing.T) {
	e := newEnv(t, "[engine]\nattach_url = \"http://127.0.0.1:9/jsonrpc\"\n")
	old := []byte("#!/bin/sh\necho old binary ran\n")
	ownBinary(t, e, old)
	if err := os.MkdirAll(e.p.DB, 0o700); err != nil { // the database cannot be opened
		t.Fatal(err)
	}
	state := update.StatePath(e.p.StateDir)
	for start := 1; start <= 2; start++ {
		if out, err := e.cmd("daemon").CombinedOutput(); err == nil {
			t.Fatalf("start %d succeeded: %s", start, out)
		}
		s := update.LoadState(state)
		if s.IsBad("dev") || s.Pending == nil || s.Pending.Starts != start {
			t.Fatalf("after failed start %d: %+v, pending %+v", start, s, s.Pending)
		}
		if b, _ := os.ReadFile(e.bin); string(b) == string(old) {
			t.Fatalf("rolled back after failed start %d", start)
		}
	}
	out, _ := e.cmd("daemon").CombinedOutput()
	if b, _ := os.ReadFile(e.bin); string(b) != string(old) {
		t.Fatalf("not rolled back on the third start: %s", out)
	}
	if string(out) == "" || !update.LoadState(state).IsBad("dev") {
		t.Fatalf("third start: output %q, state %+v", out, update.LoadState(state))
	}
	if !strings.Contains(string(out), "old binary ran") {
		t.Errorf("the previous binary did not run: %q", out)
	}
}
