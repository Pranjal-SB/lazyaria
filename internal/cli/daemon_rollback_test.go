package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

func versionScript(v string) []byte {
	return fmt.Appendf(nil, "#!/bin/sh\necho 'lazyaria %s (protocol 1)'\n", v)
}

// rollbackEnv is an isolated home whose binary is exe, with exe.old beside
// it and the running version installed by lazyaria and not yet settled.
type rollbackEnv struct {
	p     config.Paths
	exe   string
	execs []string // what execve was asked to run
}

func newRollbackEnv(t *testing.T, schema int) *rollbackEnv {
	t.Helper()
	root := t.TempDir()
	for _, k := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(k, filepath.Join(root, k))
	}
	t.Setenv("HOME", root)
	_, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(p.StateDir, 0o700)
	r := &rollbackEnv{p: p, exe: filepath.Join(root, "lazyaria")}
	os.WriteFile(r.exe, versionScript("new"), 0o755)
	os.WriteFile(update.OldPath(r.exe), versionScript("old"), 0o755)
	if err := update.Installed(update.StatePath(p.StateDir), update.ReceiptPath(os.Getenv), "0.0.9", buildinfo.Version, schema); err != nil {
		t.Fatal(err)
	}
	oldExe, oldExec := executable, execve
	t.Cleanup(func() { executable, execve = oldExe, oldExec })
	executable = func() (string, error) { return r.exe, nil }
	execve = func(path string, _ []string, _ []string) error {
		r.execs = append(r.execs, path)
		return errors.New("not in a test")
	}
	return r
}

func (r *rollbackEnv) binary(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(r.exe)
	return string(b)
}

func (r *rollbackEnv) state() update.State { return update.LoadState(update.StatePath(r.p.StateDir)) }

func TestGuardCrashLoopOnlyReads(t *testing.T) {
	r := newRollbackEnv(t, -1)
	for range 5 {
		guardCrashLoop(nil)
	}
	if s := r.state(); s.Pending == nil || s.Pending.Starts != 0 {
		t.Fatalf("pending after checks only: %+v", s.Pending)
	}
	if r.binary(t) != string(versionScript("new")) || len(r.execs) > 0 {
		t.Fatal("rolled back without a crash loop")
	}
}

func TestGuardCrashLoopRollsBackAndRunsOld(t *testing.T) {
	r := newRollbackEnv(t, -1)
	state := update.StatePath(r.p.StateDir)
	update.Started(state, buildinfo.Version)
	guardCrashLoop(nil)
	if len(r.execs) > 0 {
		t.Fatal("rolled back after one start")
	}
	update.Started(state, buildinfo.Version)
	guardCrashLoop(nil)
	if r.binary(t) != string(versionScript("old")) {
		t.Fatalf("binary after a crash loop: %q", r.binary(t))
	}
	if len(r.execs) != 1 || r.execs[0] != r.exe {
		t.Fatalf("exec'd %v, want the restored %s", r.execs, r.exe)
	}
	if s := r.state(); !s.IsBad(buildinfo.Version) || s.Pending != nil {
		t.Fatalf("state: %+v", s)
	}
}

// When the new version moved the database on, the old one cannot open it:
// keep the new binary.
func TestGuardCrashLoopKeepsNewerSchema(t *testing.T) {
	r := newRollbackEnv(t, 0)
	st, err := store.Open(r.p.DB)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if schemaOf(r.p.DB) < 1 {
		t.Fatalf("schema of a fresh database is %d", schemaOf(r.p.DB))
	}
	state := update.StatePath(r.p.StateDir)
	update.Started(state, buildinfo.Version)
	update.Started(state, buildinfo.Version)
	guardCrashLoop(nil)
	if r.binary(t) != string(versionScript("new")) || len(r.execs) > 0 {
		t.Fatal("rolled back to a binary that cannot open the database")
	}
	if s := r.state(); s.IsBad(buildinfo.Version) || s.Pending != nil {
		t.Fatalf("state: %+v", s)
	}
}

// An update installed before any daemon made the database still guards
// it: no database counts as schema 0, and the new version created one.
func TestGuardCrashLoopFreshDatabaseCountsAsSchemaZero(t *testing.T) {
	r := newRollbackEnv(t, -1)
	state := update.StatePath(r.p.StateDir)
	if got := schemaOf(r.p.DB); got != 0 {
		t.Fatalf("schemaOf with no database = %d, want 0", got)
	}
	update.Installed(state, "", "0.0.9", buildinfo.Version, schemaOf(r.p.DB))
	st, err := store.Open(r.p.DB) // the new version's daemon creates the database
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	update.Started(state, buildinfo.Version)
	update.Started(state, buildinfo.Version)
	guardCrashLoop(nil)
	if r.binary(t) != string(versionScript("new")) || len(r.execs) > 0 {
		t.Fatal("rolled back to a binary that never saw this database")
	}
}

// A daemon of the pending version is serving: one that lost the lock race
// must not roll it back, whatever the count says.
func TestGuardCrashLoopSparesAServingDaemon(t *testing.T) {
	r := newRollbackEnv(t, -1)
	l, lock, err := ipc.Listen(r.p)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	defer l.Close()
	state := update.StatePath(r.p.StateDir)
	update.Started(state, buildinfo.Version)
	update.Started(state, buildinfo.Version)
	guardCrashLoop(nil)
	if r.binary(t) != string(versionScript("new")) || len(r.execs) > 0 {
		t.Fatal("rolled back while a daemon answers on the socket")
	}
	l.Close()
	guardCrashLoop(nil)
	if r.binary(t) != string(versionScript("old")) {
		t.Fatal("no rollback once nothing answers")
	}
}

// The exec into the new binary fails: the old binary goes back.
func TestExecFailureRollsBack(t *testing.T) {
	r := newRollbackEnv(t, -1)
	r1, err := syscall.Dup(0)
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := syscall.Dup(0)
	defer syscall.Close(r2)
	d := &daemonProc{paths: r.p, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	d.execFailed((&upgradeState{listenFD: r1, lockFD: r2}).exec())
	if len(r.execs) != 1 {
		t.Fatalf("exec'd %v", r.execs)
	}
	if r.binary(t) != string(versionScript("old")) {
		t.Fatalf("binary after a failed exec: %q", r.binary(t))
	}
	if !r.state().IsBad(buildinfo.Version) {
		t.Fatal("the failed version is not recorded")
	}
}

// A newer binary already on disk is switched to, not downloaded again over
// lazyaria.old.
func TestSelfUpdateUsesNewerBinaryOnDisk(t *testing.T) {
	r := newRollbackEnv(t, -1)
	old := buildinfo.Version
	buildinfo.Version = "0.1.0"
	defer func() { buildinfo.Version = old }()
	os.WriteFile(r.exe, versionScript("0.2.0"), 0o755)
	os.WriteFile(update.OldPath(r.exe), versionScript("0.1.0"), 0o755)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); http.NotFound(w, nil) }))
	defer srv.Close()
	d := &daemonProc{paths: r.p, log: slog.New(slog.NewTextHandler(io.Discard, nil)), bus: daemon.NewBus(0), upgradeReq: make(chan struct{}, 1)}
	if err := d.selfUpdate(context.Background(), &update.Client{HTTP: srv.Client(), Base: srv.URL}, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() > 0 {
		t.Errorf("%d downloads for a version already on disk", hits.Load())
	}
	if b, _ := os.ReadFile(update.OldPath(r.exe)); string(b) != string(versionScript("0.1.0")) {
		t.Errorf("lazyaria.old was overwritten with %q", b)
	}
	select {
	case <-d.upgradeReq:
	default:
		t.Error("no upgrade was asked for")
	}
}
