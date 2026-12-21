package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// Update runs `lazyaria update`: check for a new version now and install
// it when this copy may replace itself, else print the command that
// updates it. A running daemon moves to the new binary at once, through
// the upgrade hand-off that keeps downloads running.
func Update(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := newFlags("update", out, errOut)
	if err := parseNoArgs(fs, args); err != nil {
		return flagExit(err)
	}
	_, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		return fail(errOut, "update", err)
	}
	c := update.New()
	latest, err := c.Latest(ctx)
	if err != nil {
		return fail(errOut, "update", fmt.Errorf("check for a new version: %w", err))
	}
	state := update.StatePath(p.StateDir)
	st := update.LoadState(state)
	st.Latest, st.CheckedAt = latest, time.Now()
	st.Save(state)
	have := buildinfo.Version
	switch {
	case have == "dev":
		fmt.Fprintf(out, "The latest release is %s. This is a development build, which does not update itself. Install a release with the install script from the lazyaria website.\n", latest)
		return exitOK
	case !ipc.Older(have, latest):
		fmt.Fprintf(out, "lazyaria %s is the latest version.\n", have)
		return exitOK
	case st.IsBad(latest):
		fmt.Fprintf(out, "lazyaria %s failed to start here before, so it is not installed again. You have %s.\n", latest, have)
		return exitOK
	}
	exe, err := executable()
	if err != nil {
		return fail(errOut, "update", err)
	}
	receipt := update.ReceiptPath(os.Getenv)
	if why := update.Eligible(buildinfo.Source, exe, receipt); why != "" {
		fmt.Fprintf(out, "lazyaria %s is available; you have %s.\n%s, so update it with:\n  %s\n", latest, have, upperFirst(why), update.Hint(buildinfo.Source, exe))
		return exitOK
	}
	fmt.Fprintf(out, "Downloading lazyaria %s ...\n", latest)
	if err := c.Install(ctx, latest, exe); err != nil {
		return fail(errOut, "update", err)
	}
	if err := update.Installed(state, receipt, have, latest, schemaOf(p.DB)); err != nil {
		return fail(errOut, "update", err)
	}
	fmt.Fprintf(out, "Updated lazyaria %s to %s in %s. The old one is kept as %s.\n", have, latest, exe, update.OldPath(exe))
	switchDaemon(ctx, p, latest, out)
	fmt.Fprintf(out, "What's new: %s\n", c.NotesURL(latest))
	return exitOK
}

// switchDaemon moves a running daemon to the new binary and waits for it
// to come back. With no daemon running there is nothing to do: the next
// command starts the new one.
func switchDaemon(ctx context.Context, p config.Paths, version string, out io.Writer) {
	c, err := ipc.Dial(ctx, p)
	if err != nil {
		return
	}
	err = c.Upgrade(ctx)
	c.Close()
	if err != nil {
		fmt.Fprintf(out, "The running daemon stays on the old version until it restarts: %v\n", err)
		return
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		c, err := ipc.Dial(ctx, p)
		if err != nil {
			continue
		}
		h, _, err := c.Hello(ctx, false)
		c.Close()
		if err == nil && h.DaemonVersion == version {
			fmt.Fprintln(out, "The daemon now runs it; downloads kept going.")
			return
		}
	}
	if update.LoadState(update.StatePath(p.StateDir)).IsBad(version) {
		fmt.Fprintf(out, "lazyaria %s could not start, so the previous version is back.\n", version)
		return
	}
	fmt.Fprintf(out, "The daemon did not come back on %s; run `%s doctor`.\n", version, Prog)
}

// UpdateNote prints a line about a newer release when the last check,
// by the daemon or `lazyaria update`, found one. It never goes online.
func UpdateNote(w io.Writer) {
	if buildinfo.Version == "dev" {
		return
	}
	_, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		return
	}
	st := update.LoadState(update.StatePath(p.StateDir))
	if st.Latest != "" && !st.IsBad(st.Latest) && ipc.Older(buildinfo.Version, st.Latest) {
		fmt.Fprintf(w, "lazyaria %s is available; run `%s update`.\n", st.Latest, Prog)
	}
}

func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}
