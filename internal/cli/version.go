package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
)

// Version runs `lazyaria version [--json] [--verbose]`.
func Version(_ context.Context, args []string, out, errOut io.Writer) int {
	fs := newFlags("version", out, errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	verbose := fs.Bool("verbose", false, "also print the IPC protocol version")
	if err := parseNoArgs(fs, args); err != nil {
		return flagExit(err)
	}
	switch {
	case *asJSON:
		if err := writeJSON(out, versionDoc{Version: buildinfo.Version, Protocol: buildinfo.Protocol}); err != nil {
			return fail(errOut, "version", err)
		}
	case *verbose:
		fmt.Fprintf(out, "lazyaria %s (protocol %d)\n", buildinfo.Version, buildinfo.Protocol)
	default:
		fmt.Fprintf(out, "lazyaria %s\n", buildinfo.Version)
	}
	UpdateNote(errOut) // stderr, so scripts reading the version are unaffected
	return exitOK
}
