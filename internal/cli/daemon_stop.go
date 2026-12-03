package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/creachadair/jrpc2"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

// daemonStopTimeout is long because aria2 shutdown alone may take 15 s.
const daemonStopTimeout = 30 * time.Second

// daemonStop runs `lazyaria daemon stop`: a clean exit of the running daemon.
func daemonStop(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(errOut, "usage: lazyaria daemon stop")
		return helpExit(args)
	}
	_, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		return fail(errOut, "daemon stop", err)
	}
	c, err := ipc.Dial(ctx, p) // never starts a daemon
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		fmt.Fprintln(out, "lazyaria is not running")
		return exitOK
	}
	if err != nil { // a foreign daemon or an unreadable socket is not "not running"
		return fail(errOut, "daemon stop", fmt.Errorf("%w (%w)", ipc.ErrUnreachable, err))
	}
	defer c.Close()
	if serviceActive(ctx) {
		fmt.Fprintln(errOut, "lazyaria runs as a systemd user service; stop it with: systemctl --user stop lazyaria")
		return exitRefused
	}
	st, err := c.Status(ctx)
	if err != nil {
		return fail(errOut, "daemon stop", err)
	}
	if st.PID <= 0 {
		return fail(errOut, "daemon stop", errors.New("the running daemon did not report its pid; stop it and try again"))
	}
	if err := c.Stop(ctx); err != nil {
		var je *jrpc2.Error
		if !errors.As(err, &je) || je.Code != jrpc2.MethodNotFound {
			return fail(errOut, "daemon stop", err)
		}
		// An older daemon has no daemon.stop; SIGTERM is the same exit.
		if err := syscall.Kill(st.PID, syscall.SIGTERM); err != nil {
			return fail(errOut, "daemon stop", fmt.Errorf("stop the running daemon (pid %d): %w", st.PID, err))
		}
	}
	if err := waitExit(st.PID, daemonStopTimeout); err != nil {
		return fail(errOut, "daemon stop", err)
	}
	fmt.Fprintln(out, "stopped")
	return exitOK
}

// serviceActive reports whether the systemd user service is running; any
// missing piece (unit file, systemctl) means it is not.
func serviceActive(ctx context.Context) bool {
	if _, err := os.Stat(filepath.Join(configHome(), "systemd", "user", "lazyaria.service")); err != nil {
		return false
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	return systemctl(ctx, io.Discard, "is-active", "--quiet", "lazyaria") == nil
}
