package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/logging"
)

// NMHost is the hidden `lazyaria nm-host`: the native messaging host a
// browser starts for the extension. It speaks length-prefixed JSON on
// stdin and stdout and nothing else may reach stdout.
func NMHost(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprintln(errOut, "usage: lazyaria nm-host (a browser starts this; there is nothing to run by hand)")
		return exitOK
	}
	if !browser.CallerAllowed(args) {
		fmt.Fprintln(errOut, "lazyaria nm-host: only the lazyaria browser extension starts this; use `lazyaria browser status` instead")
		return exitRuntime
	}
	s, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		// Still answer: hello works and a request gets the config error.
		bad := func(context.Context) (browser.Capturer, error) { return nil, &browser.ConfigError{Err: err} }
		if serr := browser.Serve(ctx, stdin, out, bad, buildinfo.Version, nil); serr != nil {
			fmt.Fprintf(errOut, "lazyaria nm-host: %v\n", serr)
			return exitRuntime
		}
		return exitOK
	}
	exe, err := executable()
	if err != nil {
		fmt.Fprintf(errOut, "lazyaria nm-host: %v\n", err)
		return exitRuntime
	}
	// shortcut: the host and the daemon may rotate the same log file; use a
	// separate host log if lines go missing.
	log, closer := logging.New(logging.Options{File: p.Log, Level: logLevel(s.Log.Level)})
	defer closer.Close()
	dial := func(ctx context.Context) (browser.Capturer, error) {
		c, err := handshake(ctx, p, s.Daemon.AutoStart, exe, ipc.RoleCapture)
		if err != nil {
			if !s.Daemon.AutoStart {
				err = fmt.Errorf("%w: %w", err, browser.ErrAutoStartOff)
			}
			return nil, err
		}
		c.Redial = nil // capture.add and capture.page must never be sent twice
		return c, nil
	}
	if err := browser.Serve(ctx, stdin, out, dial, buildinfo.Version, log); err != nil {
		log.Error("nm-host stopped", "err", err)
		return exitRuntime
	}
	return exitOK
}
