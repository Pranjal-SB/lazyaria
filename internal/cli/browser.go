package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// Browser runs `lazyaria browser install [--crx FILE] [BROWSER...] |
// uninstall [BROWSER...] | status [--json]`.
func Browser(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 0 || isHelp(args[0]) {
		return printHelp("browser", args, out, errOut)
	}
	sub, args := args[0], args[1:]
	e := browser.EnvFromOS()
	fs := newFlags("browser "+sub, out, errOut)
	var (
		crxFile *string
		asJSON  *bool
	)
	switch sub {
	case "install":
		crxFile = fs.String("crx", "", "use this extension file instead of looking for one")
	case "status":
		asJSON = fs.Bool("json", false, "print JSON")
	case "uninstall":
	default:
		fmt.Fprintf(errOut, "%s browser: unknown subcommand %q. Use install, uninstall or status.\n", Prog, sub)
		return exitUsage
	}
	ids, err := parseArgs(fs, args)
	if err != nil {
		return flagExit(err)
	}
	if crxFile != nil && *crxFile != "" {
		if _, serr := os.Stat(*crxFile); serr != nil {
			return fail(errOut, "browser install", usagef("%s does not exist", *crxFile))
		}
	}
	if sub == "status" && len(ids) > 0 {
		fmt.Fprintf(errOut, "%s browser status: unexpected argument %q\n", Prog, ids[0])
		return exitUsage
	}

	var st []browser.Status
	switch sub {
	case "install":
		exe, xerr := executable()
		if xerr != nil {
			return fail(errOut, "browser", xerr)
		}
		o := installOptions(exe, *crxFile)
		if len(ids) == 0 && len(browser.Detect(e)) == 0 {
			return noBrowsers(errOut)
		}
		st, err = browser.Install(ctx, e, o, ids...)
	case "uninstall":
		st, err = browser.Uninstall(e, out, ids...)
	default:
		st = browser.StatusAll(e)
		if len(st) == 0 && !*asJSON {
			noBrowsers(errOut)
			return exitOK
		}
	}
	if err != nil {
		if sub != "status" {
			return exitCodeUsageOr(errOut, "browser "+sub, err)
		}
		return fail(errOut, "browser", err)
	}
	if asJSON != nil && *asJSON {
		if st == nil {
			st = []browser.Status{}
		}
		if err := writeJSON(out, st); err != nil {
			return fail(errOut, "browser", err)
		}
	} else {
		printBrowsers(out, st)
	}
	for _, s := range st {
		if s.State == browser.Broken {
			return exitRuntime
		}
	}
	return exitOK
}

// installOptions say where the extension file may come from: the --crx
// file, next to the binary, the cache, and last a checked download.
func installOptions(exe, crxFile string) browser.InstallOptions {
	return browser.InstallOptions{Exe: exe, Version: buildinfo.Version, CRX: crxFile,
		Fetch: func(ctx context.Context, v string) ([]byte, error) {
			return update.New().FetchAsset(ctx, v, "lazyaria.crx", 10<<20)
		}}
}

// tuiBrowsers lets the TUI run what `browser install` and `uninstall` do.
type tuiBrowsers struct{ e browser.Env }

// Status is what is on disk. A development build has no signed extension
// to connect a Chromium browser with, so it offers none.
func (b tuiBrowsers) Status() []browser.Status {
	st := browser.StatusAll(b.e)
	if buildinfo.Version != "dev" {
		return st
	}
	if _, err := browser.FindCRX(context.Background(), b.e, browser.InstallOptions{Version: buildinfo.Version}); err != nil {
		for i, s := range st {
			if k, ok := browser.ByID(s.ID); ok && k.Kind == browser.Chromium {
				st[i].Offer = false
			}
		}
	}
	return st
}

func (b tuiBrowsers) Install(ctx context.Context, ids ...string) ([]browser.Status, error) {
	exe, err := executable()
	if err != nil {
		return nil, err
	}
	return browser.Install(ctx, b.e, installOptions(exe, ""), ids...)
}

func (b tuiBrowsers) Uninstall(ids ...string) ([]browser.Status, error) {
	return browser.Uninstall(b.e, nil, ids...)
}

// exitCodeUsageOr reports a setup error; a wrong browser name is a usage error.
func exitCodeUsageOr(errOut io.Writer, cmd string, err error) int {
	fmt.Fprintf(errOut, "%s %s: %v\n", Prog, cmd, err)
	if strings.HasPrefix(err.Error(), "unknown browser") {
		return exitUsage
	}
	return exitRuntime
}

func noBrowsers(errOut io.Writer) int {
	names := make([]string, len(browser.Known))
	for i, b := range browser.Known {
		names[i] = b.Name
	}
	fmt.Fprintf(errOut, "%s browser: no supported browser found (looked for: %s)\n", Prog, strings.Join(names, ", "))
	return exitRuntime
}

func printBrowsers(out io.Writer, st []browser.Status) {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, s := range st {
		mark := "-"
		switch s.State {
		case browser.Connected:
			mark = "✓"
		case browser.Broken:
			mark = "✗"
		}
		fmt.Fprintf(tw, "%s %s\t%s\n", mark, s.Name, s.Detail)
		if s.Fix != "" {
			fmt.Fprintf(tw, "\tfix: %s\n", s.Fix)
		}
	}
	tw.Flush()
}
