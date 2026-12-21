package cli

import (
	"context"
	"fmt"
	"io"
)

// Move runs `lazyaria move <job>... top|up|down|bottom`: change which
// waiting download starts next.
func Move(ctx context.Context, args []string, out, errOut io.Writer) int {
	pos, err := parseArgs(newFlags("move", out, errOut), args)
	if err != nil {
		return flagExit(err)
	}
	// Checked before any connection, so bad usage exits 2 whether or not
	// a daemon is reachable.
	to := ""
	if len(pos) > 0 {
		to = pos[len(pos)-1]
	}
	word := map[string]string{"top": "to the top", "up": "up one", "down": "down one", "bottom": "to the bottom"}
	if len(pos) < 2 || word[to] == "" {
		return fail(errOut, "move", usagef("give top, up, down or bottom last: %s move <job>... top|up|down|bottom", Prog))
	}
	c, err := connect(ctx)
	if err != nil {
		return fail(errOut, "move", err)
	}
	defer c.Close()
	ids, jobs, err := resolveIDs(ctx, c, pos[:len(pos)-1])
	if err != nil {
		return fail(errOut, "move", err)
	}
	res, err := c.Move(ctx, ids, to)
	if err != nil {
		return fail(errOut, "move", err)
	}
	for _, id := range res.Moved {
		fmt.Fprintf(out, "moved %s %s\n", jobRef(jobs, id), word[to])
	}
	for _, id := range res.Skipped {
		fmt.Fprintf(out, "%s is not waiting; only waiting downloads move\n", jobRef(jobs, id))
	}
	return exitOK
}
