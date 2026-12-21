package cli

import (
	"context"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/desktop"
	"github.com/Pranjal-SB/lazyaria/internal/desktop/icons"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
)

// desktopEnv is the machine the desktop command looks at; tests swap it.
var desktopEnv = browser.EnvFromOS

// Desktop runs `lazyaria desktop install|uninstall|status [--json] [app|links]`.
func Desktop(_ context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 0 || isHelp(args[0]) {
		return printHelp("desktop", args, out, errOut)
	}
	sub, args := args[0], args[1:]
	fs := newFlags("desktop "+sub, out, errOut)
	var asJSON *bool
	switch sub {
	case "status":
		asJSON = fs.Bool("json", false, "print JSON")
	case "install", "uninstall":
	default:
		fmt.Fprintf(errOut, "%s desktop: unknown subcommand %q. Use install, uninstall or status.\n", Prog, sub)
		return exitUsage
	}
	names, err := parseArgs(fs, args)
	if err != nil {
		return flagExit(err)
	}
	var ps []desktop.Part
	for _, n := range names {
		p, err := desktop.ParsePart(n)
		if err != nil {
			fmt.Fprintf(errOut, "%s desktop %s: %v\n", Prog, sub, err)
			return exitUsage
		}
		ps = append(ps, p)
	}
	e := desktopEnv()
	if !desktop.Supported(e) {
		fmt.Fprintf(errOut, "%s desktop: not supported on this platform yet\n", Prog)
		return exitRuntime
	}

	var st []desktop.Status
	switch sub {
	case "install":
		exe, xerr := executable()
		if xerr != nil {
			return fail(errOut, "desktop", xerr)
		}
		st, err = desktop.Install(e, exe, icons.FS, ps...)
	case "uninstall":
		st, err = desktop.Uninstall(e, ps...)
	default:
		st = desktop.StatusAll(e, ps...)
	}
	code := exitOK
	if asJSON != nil && *asJSON {
		if werr := writeJSON(out, st); werr != nil {
			return fail(errOut, "desktop", werr)
		}
	} else {
		if err == nil && sub != "status" {
			for _, p := range ps {
				fmt.Fprintf(out, "%s the %s\n", map[string]string{"install": "added", "uninstall": "removed"}[sub], desktopPartName(p))
			}
			if len(ps) == 0 {
				fmt.Fprintf(out, "%s the app entry and the magnet and .torrent links\n", map[string]string{"install": "added", "uninstall": "removed"}[sub])
			}
		}
		printDesktop(out, st, sub != "status")
	}
	if err != nil {
		fmt.Fprintf(errOut, "%s desktop %s: %v\n", Prog, sub, err)
		code = exitRuntime
	}
	for _, s := range st {
		if s.State == desktop.Broken {
			code = exitRuntime
		}
	}
	return code
}

func desktopPartName(p desktop.Part) string {
	if p == desktop.Links {
		return "magnet and .torrent links"
	}
	return "app entry"
}

// printDesktop writes one row per part. After an install or uninstall the
// hint is not a fix: nothing failed.
func printDesktop(out io.Writer, st []desktop.Status, changed bool) {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, s := range st {
		mark := "○"
		switch s.State {
		case desktop.Installed, desktop.Default:
			mark = "✓"
		case desktop.Broken:
			mark = "✗"
		}
		fmt.Fprintf(tw, "%s %s\t%s\n", mark, s.Name, s.Detail)
		switch {
		case s.Fix == "":
		case changed && s.State != desktop.Broken:
			fmt.Fprintf(tw, "\tto change that: %s\n", s.Fix)
		default:
			fmt.Fprintf(tw, "\tfix: %s\n", s.Fix)
		}
	}
	tw.Flush()
}

// tuiDesktop lets the TUI run what `desktop install`, `uninstall` and `status` do.
type tuiDesktop struct{ e browser.Env }

// newTUIDesktop is nil, not a typed nil, where desktop entries do not exist.
func newTUIDesktop() tui.DesktopSetup {
	e := desktopEnv()
	if !desktop.Supported(e) {
		return nil
	}
	return tuiDesktop{e}
}

func (d tuiDesktop) Status() []desktop.Status { return desktop.StatusAll(d.e) }

func (d tuiDesktop) Install(parts ...desktop.Part) ([]desktop.Status, error) {
	exe, err := executable()
	if err != nil {
		return nil, err
	}
	return desktop.Install(d.e, exe, icons.FS, parts...)
}

func (d tuiDesktop) Uninstall(parts ...desktop.Part) ([]desktop.Status, error) {
	return desktop.Uninstall(d.e, parts...)
}

func (d tuiDesktop) Session() bool { return desktop.Session(d.e) }
