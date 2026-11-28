package cli

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"syscall"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// Seams for tests: where our binary is, and how it is executed.
var (
	executable = os.Executable
	execve     = syscall.Exec
)

// schemaOf is the database schema version: 0 when there is no database
// yet, -1 when it cannot be read.
func schemaOf(db string) int {
	v, err := store.SchemaVersion(db)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		return -1
	}
	return v
}

// daemonAnswers reports whether a daemon accepts connections on the
// socket. In a hand-off the socket is our own inherited one, so it does
// not count.
func daemonAnswers(p config.Paths) bool {
	if _, ok := os.LookupEnv(handoffEnv); ok {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, err := ipc.Dial(ctx, p)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// rollbackUpdate puts the previous binary back when the version lazyaria
// installed last cannot run, and records it so it is never tried again.
// It reports whether the previous binary is back.
func rollbackUpdate(p config.Paths, why string) bool {
	exe, err := executable()
	if err != nil {
		return false
	}
	bad, err := update.Rollback(update.StatePath(p.StateDir), update.ReceiptPath(os.Getenv), exe, schemaOf(p.DB))
	switch {
	case errors.Is(err, update.ErrSchemaMoved):
		slog.Error("not rolling back a failed update", "version", bad, "problem", why, "reason", err)
	case err != nil:
		slog.Error("could not put the previous lazyaria back; reinstall it", "err", err, "command", update.InstallScript)
	case bad != "":
		slog.Error("rolled back a failed update; it will not be installed again", "version", bad, "problem", why)
		return true
	}
	return false
}

// guardCrashLoop runs first in every daemon. When the version installed
// last has taken the lock maxStarts times without settling, it puts the
// previous binary back and runs that instead, keeping any hand-off from
// the daemon before. It only reads the count: daemon.run counts a start
// once it holds the lock, so daemons that lose the race never count. A
// daemon that answers on the socket is serving, so it is not rolled back
// by one that is about to lose the race to it.
func guardCrashLoop(flags map[string]string) {
	_, p, err := resolveLocal(os.Environ(), flags)
	if err != nil || !update.CrashLooping(update.StatePath(p.StateDir), buildinfo.Version) || daemonAnswers(p) {
		return
	}
	if !rollbackUpdate(p, "keeps failing to start") {
		return
	}
	if exe, err := executable(); err == nil {
		err = execve(exe, os.Args, os.Environ()) // returns only on failure
		slog.Error("run the previous lazyaria", "err", err)
	}
}

// execFailed runs when the exec into a new binary failed: the daemon
// shuts down, and the binary lazyaria installed goes back to the old one.
func (d *daemonProc) execFailed(err error) {
	d.log.Error("upgrade failed; shutting down instead", "err", err)
	rollbackUpdate(d.paths, "could not start")
}
