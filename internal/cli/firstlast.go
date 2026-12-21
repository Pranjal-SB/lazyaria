package cli

import (
	"context"
	"fmt"
	"io"
)

// FirstLast runs `lazyaria first-last <job>... on|off`: download a
// torrent's first and last pieces first, so a video can be previewed.
func FirstLast(ctx context.Context, args []string, out, errOut io.Writer) int {
	pos, err := parseArgs(newFlags("first-last", out, errOut), args)
	if err != nil {
		return flagExit(err)
	}
	// Checked before any connection, so bad usage exits 2 whether or not
	// a daemon is reachable.
	if len(pos) == 0 || (pos[len(pos)-1] != "on" && pos[len(pos)-1] != "off") {
		if len(pos) > 0 {
			return fail(errOut, "first-last", usagef("%q is not on or off. Usage: %s first-last <job>... on|off", pos[len(pos)-1], Prog))
		}
		return fail(errOut, "first-last", usagef("give a job and on or off. Usage: %s first-last <job>... on|off", Prog))
	}
	state := pos[len(pos)-1]
	if len(pos) == 1 {
		return fail(errOut, "first-last", usagef("give at least one job number like 14 (see `%s list`)", Prog))
	}
	c, err := connect(ctx)
	if err != nil {
		return fail(errOut, "first-last", err)
	}
	defer c.Close()
	ids, jobs, err := resolveIDs(ctx, c, pos[:len(pos)-1])
	if err != nil {
		return fail(errOut, "first-last", err)
	}
	if err := c.SetFirstLast(ctx, ids, state == "on"); err != nil {
		return fail(errOut, "first-last", err)
	}
	for _, id := range ids {
		fmt.Fprintf(out, "first and last pieces first: %s for %s\n", state, jobRef(jobs, id))
	}
	return exitOK
}
