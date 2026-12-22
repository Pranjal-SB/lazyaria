package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
)

// configUsages is the usage line of each config subcommand.
var configUsages = map[string]string{
	"list":  "config list [--json] [--all]",
	"get":   "config get [--json] [--raw] KEY",
	"set":   "config set KEY VALUE",
	"reset": "config reset KEY",
	"edit":  "config edit",
	"path":  "config path",
	"keys":  "config keys [--json]",
}

// configUsage is the usage line of config, or of one subcommand.
func configUsage(sub string) string {
	if u, ok := configUsages[sub]; ok {
		return fmt.Sprintf("usage: %s %s", Prog, u)
	}
	return fmt.Sprintf("usage: %s config list | get | set | reset | edit | path | keys\nRun \"%[1]s config <subcommand> -h\" for one subcommand.", Prog)
}

// configFilePaths finds the config file without reading any setting: the
// file's own location does not depend on one, and it may be the broken file
// the user is looking for.
func configFilePaths() (config.Paths, error) {
	s, _, _, _ := config.Load("", nil, nil, nil)
	return config.ResolvePaths(s, os.Getenv)
}

// Config runs `lazyaria config list|get|set|reset|edit|path|keys`.
func Config(ctx context.Context, args []string, out, errOut io.Writer) int {
	// A KEY or VALUE is taken verbatim, so only the word after the
	// subcommand can ask for help: `config set -h`, not `config set k -h`.
	// list and keys print their flags for -h below.
	subHelp := len(args) > 1 && isHelp(args[1]) && args[0] != "list" && args[0] != "keys"
	if len(args) == 0 || isHelp(args[0]) || subHelp {
		w, sub := errOut, ""
		if helpExit(args[:min(len(args), 2)]) == exitOK {
			w = out
		}
		if subHelp {
			sub = args[0]
		}
		fmt.Fprintln(w, configUsage(sub))
		return helpExit(args[:min(len(args), 2)])
	}
	sub, rest := args[0], args[1:]
	want := map[string]int{"list": 0, "keys": 0, "path": 0, "edit": 0, "get": 1, "reset": 1, "set": 2}
	n, ok := want[sub]
	if !ok {
		fmt.Fprintf(errOut, "%s config: unknown subcommand %q\n%s\n", Prog, sub, configUsage(""))
		return exitUsage
	}
	// Values are taken verbatim: "--max-tries=5" and "-1" are values, not flags.
	pos, asJSON, all, raw := rest, new(bool), new(bool), new(bool)
	if sub == "list" || sub == "keys" || sub == "get" {
		fs := newFlags("config "+sub, out, errOut)
		asJSON = fs.Bool("json", false, "print JSON")
		switch sub {
		case "list":
			all = fs.Bool("all", false, "also list settings that nothing uses yet")
		case "get":
			raw = fs.Bool("raw", false, "print the value only")
		}
		var err error
		if pos, err = parseArgs(fs, rest); err != nil {
			return flagExit(err)
		}
	}
	if len(pos) != n {
		fmt.Fprintln(errOut, configUsage(sub))
		return exitUsage
	}
	switch sub {
	case "path":
		p, err := configFilePaths()
		if err != nil {
			return fail(errOut, "config", err)
		}
		fmt.Fprintln(out, p.ConfigFile)
		return exitOK
	case "edit":
		return fail(errOut, "config edit", configEdit(ctx, out, errOut))
	}
	if sub != "list" && sub != "keys" && !knownKey(pos[0]) {
		return fail(errOut, "config", usagef("unknown setting %q (run `lazyaria config list` to see all keys)", pos[0]))
	}
	if sub == "set" {
		// Same validation as the daemon, so a bad value is a usage error.
		scratch := &config.Settings{Keys: map[string][]string{}, Theme: map[string]string{}}
		if err := config.Set(scratch, pos[0], pos[1]); err != nil {
			return fail(errOut, "config", usageError{err.Error()})
		}
	}

	c, err := connect(ctx)
	if err != nil {
		return fail(errOut, "config", err)
	}
	defer c.Close()
	switch sub {
	case "get":
		e, err := c.ConfigGet(ctx, pos[0])
		if err != nil {
			return fail(errOut, "config", err)
		}
		v := textutil.MaskSetting(e.Key, e.Value)
		switch {
		case *asJSON:
			return fail(errOut, "config", writeJSON(out, settingDocs([]ipc.ConfigEntry{e})[0]))
		case *raw:
			fmt.Fprintln(out, fmtValue(v))
		default:
			fmt.Fprintf(out, "%s (%s)\n", fmtValue(v), e.Source)
		}
	case "set":
		if err := c.ConfigSet(ctx, pos[0], pos[1]); err != nil {
			return fail(errOut, "config", err)
		}
		if config.Unused(pos[0]) {
			fmt.Fprintf(errOut, "%s config: warning: %s is not used yet; it is saved for a later version\n", Prog, pos[0])
		}
		appliesWhen(out, pos[0], pos[0]+" = "+fmtValue(pos[1]))
	case "reset":
		if err := c.ConfigReset(ctx, pos[0]); err != nil {
			return fail(errOut, "config", err)
		}
		appliesWhen(out, pos[0], pos[0]+" reset to its default")
	default: // list, keys
		ents, err := c.ConfigList(ctx)
		if err != nil {
			return fail(errOut, "config", err)
		}
		if sub == "keys" {
			ents = keyEntries(ents)
		}
		if sub == "list" && !*all && !*asJSON {
			ents = slices.DeleteFunc(ents, func(e ipc.ConfigEntry) bool { return config.Unused(e.Key) })
		}
		if *asJSON {
			return fail(errOut, "config", writeJSON(out, settingDocs(ents)))
		}
		printSettings(out, ents)
	}
	return exitOK
}

// keyEntries is one entry per key action: what the user bound, else the
// default keys.
func keyEntries(ents []ipc.ConfigEntry) []ipc.ConfigEntry {
	set := map[string]ipc.ConfigEntry{}
	for _, e := range ents {
		if strings.HasPrefix(e.Key, "keys.") {
			set[e.Key] = e
		}
	}
	var out []ipc.ConfigEntry
	for _, d := range tui.KeyHelp() {
		key := "keys." + d.Action
		if e, ok := set[key]; ok {
			out = append(out, e)
			continue
		}
		keys := make([]any, len(d.Keys))
		for i, k := range d.Keys {
			keys[i] = k
		}
		out = append(out, ipc.ConfigEntry{Key: key, Value: keys, Source: "default", Live: true, Help: "Keys bound to this action."})
	}
	return out
}

func printSettings(out io.Writer, ents []ipc.ConfigEntry) {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, e := range ents {
		var notes []string
		if !e.Live {
			notes = append(notes, "restart needed")
		}
		if config.Unused(e.Key) {
			notes = append(notes, "not used yet")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", e.Key, fmtValue(textutil.MaskSetting(e.Key, e.Value)), e.Source, strings.Join(notes, ", "))
	}
	tw.Flush()
}

// appliesWhen says when a changed setting takes effect, if not at once:
// the daemon reads some only at start. An open terminal interface
// re-reads its own as soon as they change.
func appliesWhen(out io.Writer, key, what string) {
	when := "applied now"
	if e, ok := schemaByKey()[key]; ok && !e.Live {
		when = "takes effect after the daemon restarts"
	}
	fmt.Fprintf(out, "%s; %s\n", what, when)
}
