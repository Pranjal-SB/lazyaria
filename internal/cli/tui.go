package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/charmbracelet/x/term"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// Changelog is CHANGELOG.md, embedded by main, for the What's new screen.
var Changelog string

// TUI runs the terminal interface, which `lazyaria` with no command opens
// in a terminal.
func TUI(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) > 0 {
		return fail(errOut, "", usagef("unexpected argument %q", args[0]))
	}
	return runTUI(ctx, out, errOut, false)
}

// Setup runs `lazyaria setup`: the terminal interface with the first-run
// screen open, to go through those choices again.
func Setup(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(errOut, "usage: lazyaria setup")
		return helpExit(args)
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return fail(errOut, "setup", usagef("setup needs a terminal"))
	}
	return runTUI(ctx, out, errOut, true)
}

func runTUI(ctx context.Context, out, errOut io.Writer, setup bool) int {
	s, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		return fail(errOut, "", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return fail(errOut, "", err)
	}
	var installing sync.RWMutex
	dial := notWhileInstalling(&installing, func(ctx context.Context) (*ipc.Client, error) {
		c, err := handshake(ctx, p, s.Daemon.AutoStart, exe, "")
		if err != nil {
			return nil, err
		}
		c.Redial = nil // the TUI reconnects, re-subscribes and re-fetches itself
		return c, nil
	})
	if c, err := dial(ctx); err == nil {
		applyOverrides(ctx, c, s) // a daemon that cannot list them leaves the local ones
		c.Close()
	}
	go tui.NerdFontInstalled() // warm the cached font lookup off the UI goroutine
	note, err := tui.Run(ctx, tui.Options{
		Dial: func(ctx context.Context) (tui.Daemon, error) {
			c, err := dial(ctx)
			if err != nil {
				return nil, err
			}
			return c, nil
		},
		Settings:     s,
		Reload:       reloader(os.Environ()),
		Setup:        setup,
		StartAtLogin: startAtLogin(&installing, serviceInstaller()),
		Browsers:     tuiBrowsers{browser.EnvFromOS()},
		Desktop:      newTUIDesktop(),
		LocalFiles:   true,
		CrashDir:     p.StateDir,
		Prog:         Prog,
		NerdFont:     tui.NerdFontInstalled,

		Changelog: Changelog,
		Notes:     update.New().Notes,
		UpdatedTo: updatedTo(p.StateDir, buildinfo.Version),
	})
	if err != nil {
		return fail(errOut, "", err)
	}
	if note != "" {
		fmt.Fprintln(out, note)
	}
	return exitOK
}

// Setting up the login service stops the running daemon. A dial in that
// gap would start another one, which would take the lock from the
// service's, so no dial runs while an install does.

// notWhileInstalling makes dial wait for an install that is running.
func notWhileInstalling(installing *sync.RWMutex, dial func(context.Context) (*ipc.Client, error)) func(context.Context) (*ipc.Client, error) {
	return func(ctx context.Context) (*ipc.Client, error) {
		installing.RLock()
		defer installing.RUnlock()
		return dial(ctx)
	}
}

// startAtLogin runs install for the first-run screen with no dial at the
// same time, or is nil when there is nothing to install with.
func startAtLogin(installing *sync.RWMutex, install func(context.Context) error) func(context.Context) error {
	if install == nil {
		return nil
	}
	return func(ctx context.Context) error {
		installing.Lock()
		defer installing.Unlock()
		return install(ctx)
	}
}

// serviceInstaller runs `service install`, or is nil where there is no
// systemd user service to install.
func serviceInstaller() func(context.Context) error {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return nil
	}
	return func(ctx context.Context) error {
		var b bytes.Buffer
		if Service(ctx, []string{"install"}, &b, &b) != exitOK {
			return errors.New(strings.Join(strings.Fields(b.String()), " "))
		}
		return nil
	}
}

// reloader re-reads the settings the way the TUI started with them: the
// config file and the environment, then the daemon's overrides.
func reloader(env []string) func(context.Context, tui.Daemon) (*config.Settings, error) {
	return func(ctx context.Context, d tui.Daemon) (*config.Settings, error) {
		s, _, err := resolveLocal(env, nil)
		if err != nil {
			return nil, err
		}
		if err := applyOverrides(ctx, d, s); err != nil {
			return nil, err
		}
		return s, nil
	}
}

// applyOverrides puts the settings changed in the daemon (config set) on
// top of the local ones.
func applyOverrides(ctx context.Context, c interface {
	ConfigList(context.Context) ([]ipc.ConfigEntry, error)
}, s *config.Settings) error {
	es, err := c.ConfigList(ctx)
	if err != nil {
		return err
	}
	for _, e := range es {
		if e.Source == "override" {
			config.Set(s, e.Key, e.Text()) // one this build does not know stays out
		}
	}
	return nil
}

// updatedTo is version on its first run after an update, so the interface
// says so once; otherwise "". A rollback or downgrade is not an update.
func updatedTo(stateDir, version string) string {
	if version == "dev" {
		return ""
	}
	prev := update.FirstRunOf(filepath.Join(stateDir, "seen-version"), version)
	if prev == "" || !ipc.Older(prev, version) {
		return ""
	}
	return version
}
