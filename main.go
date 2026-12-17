package main

// The reference pages in docs/reference are generated from the code below
// and the settings schema, and docs/install.sh is a copy of install.sh for
// the Pages site; docs_test.go fails when they are out of date. The frames
// the website shows before its live terminal loads are recorded from the
// terminal interface by the second generator.
//go:generate go test -count=1 -run ^(TestReferenceDocs|TestInstallScriptCopy|TestExtensionNames)$ . -args -update-docs
//go:generate go run ./cmd/lazyaria-frames -features site/src/data/features.json -out site/src/frames -beats site/src/data/beats.json

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/charmbracelet/x/term"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/cli"
)

// commands maps a subcommand name to its handler. Subcommands register here.
// The help text is static on purpose: a help handler that ranged over this map
// would be an initialization cycle.
var commands = map[string]func(ctx context.Context, args []string, out, errOut io.Writer) int{
	"version":    cmdVersion,
	"help":       cmdHelp,
	"daemon":     cli.Daemon,
	"add":        cli.Add,
	"list":       cli.List,
	"show":       cli.Show,
	"status":     cli.Status,
	"pause":      cli.Pause,
	"resume":     cli.Resume,
	"move":       cli.Move,
	"remove":     cli.Remove,
	"refresh":    cli.Refresh,
	"seed":       cli.Seed,
	"first-last": cli.FirstLast,
	"undo":       cli.Undo,
	"config":     cli.Config,
	"doctor":     cli.Doctor,
	"logs":       cli.Logs,
	"service":    cli.Service,
	"setup":      cli.Setup,
	"update":     cli.Update,
	"browser":    cli.Browser,
	"desktop":    cli.Desktop,
	"open-link":  cli.OpenLink, // started by the desktop's links entry; not in the usage text
	"nm-host":    cli.NMHost,   // started by a browser; not in the usage text
}

const usage = `usage: lazyaria <command> [args]
       lazyaria    open the terminal interface (in a terminal)
       lazyaria <link|magnet|file.torrent|->...
                   same as lazyaria add

commands:
  add [--dir D] [--out F] [--paused] [--wait] [--force] [--video] <link|file.torrent|->...
            queue downloads; - reads links from stdin; --wait exits 0
            when all finish, 1 if any fails; --force downloads a link
            that is already in the list; --video resolves a video page
            with yt-dlp first
  list [--json] [--all] [--limit N]
            show jobs; --all includes finished ones; --limit shows
            at most N
  show [--json] <job>
            one job: files, sources, piece map and history
  status [--json]
            daemon and engine status
  pause|resume <job>...
            a job is its number (14 or #14) or the start of its id
  move <job>... top|up|down|bottom
            change which waiting download starts next
  remove [--delete-files] <job>...
            prints an undo command that works for remove.undo_seconds
  undo <token>
            bring back what a remove took, files included
  refresh <job> <link>
            give a download a fresh link; it keeps its progress and
            its name
  seed [--ratio R] [--minutes M] <job>...
            set when a torrent stops seeding: at share ratio R or
            after M minutes; minutes 0 stops seeding
  first-last <job>... on|off
            download a torrent's first and last pieces first, so a
            video can be previewed
  config list [--json] | get KEY | set KEY VALUE | reset KEY | edit | path | keys
  doctor [--json] [--restart-engine]
            check the setup and say how to fix what is wrong
  logs [-f]  show the daemon log; -f keeps following it
  service install|uninstall
            run the daemon as a systemd user service
  setup     go through the first-run choices again in the
            terminal interface
  browser install|uninstall|status
            connect lazyaria to your browsers
  desktop install|uninstall|status [--json] [app|links]
            add lazyaria to the app list (app) and open magnet links
            and .torrent files with it (links); both when none is named
  update    install a newer lazyaria now if one is out, or print
            the command that updates this copy
  daemon [--detach] [--mode on-demand|always] | stop
            run the daemon (normally started automatically), or
            stop the running one cleanly
  version   print the version and IPC protocol
  help      show this help

exit codes: 0 ok, 1 error, 2 usage, 3 daemon unreachable, 4 duplicate or refused
`

// changelog is shown in the terminal interface's What's new screen.
//
//go:embed CHANGELOG.md
var changelog string

func main() {
	cli.Changelog = changelog
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal the default action is back, so a second one
	// ends a slow shutdown at once.
	context.AfterFunc(ctx, stop)
	code := run(ctx, os.Args, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cli.Prog = "lazyaria"
	if len(args) > 0 && filepath.Base(args[0]) == "laria" { // the short alias
		cli.Prog = "laria"
	}
	if len(args) < 2 {
		// Scripts keep getting usage; only a terminal opens the interface.
		if f, ok := stdout.(*os.File); ok && term.IsTerminal(f.Fd()) && term.IsTerminal(os.Stdin.Fd()) {
			return cli.TUI(ctx, nil, stdout, stderr)
		}
		fmt.Fprint(stderr, usageText())
		return 2
	}
	cmd, ok := commands[args[1]]
	if !ok && addShorthand(args[1]) {
		return cli.Add(ctx, args[1:], stdout, stderr)
	}
	if !ok {
		fmt.Fprintf(stderr, "%s: unknown command %q. Run \"%[1]s help\" to see the commands.\n", cli.Prog, args[1])
		return 2
	}
	return cmd(ctx, args[2:], stdout, stderr)
}

// addShorthand reports whether a first argument that is not a command is
// something to download, so "laria <link>" means "laria add <link>". A typo
// of a command matches none of these and still gets "unknown command".
func addShorthand(arg string) bool {
	lower := strings.ToLower(arg)
	if arg == "-" || strings.Contains(arg, "://") || strings.HasPrefix(lower, "magnet:") {
		return true
	}
	if strings.HasSuffix(lower, ".torrent") {
		st, err := os.Stat(arg)
		return err == nil && st.Mode().IsRegular()
	}
	return false
}

// usageText is usage under the name the binary was invoked as.
func usageText() string {
	return strings.ReplaceAll(usage, "lazyaria", cli.Prog)
}

func cmdVersion(_ context.Context, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet(cli.Prog+" version", flag.ContinueOnError)
	fs.SetOutput(errOut)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(errOut, "%s version: unexpected argument %q. Run \"%[1]s help\" to see the commands.\n", cli.Prog, fs.Arg(0))
		return 2
	}
	fmt.Fprintf(out, "lazyaria %s (protocol %d)\n", buildinfo.Version, buildinfo.Protocol)
	cli.UpdateNote(errOut) // stderr, so scripts reading the version are unaffected
	return 0
}

func cmdHelp(_ context.Context, _ []string, out, _ io.Writer) int {
	fmt.Fprint(out, usageText())
	return 0
}
