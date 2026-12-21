package cli

import (
	"context"
	"flag"
	"io"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

// seedFlags defines the flags of seed on fs.
func seedFlags(fs *flag.FlagSet) (ratio *float64, minutes *int) {
	return fs.Float64("ratio", 0, "stop seeding at this share ratio (0 = no ratio target)"),
		fs.Int("minutes", 0, "stop seeding after this many minutes (0 = do not seed)")
}

// seedValues reads which of the flags were given and checks them.
func seedValues(fs *flag.FlagSet, ratio *float64, minutes *int) (r *float64, m *int, err error) {
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "ratio":
			r = ratio
		case "minutes":
			m = minutes
		}
	})
	switch {
	case r == nil && m == nil:
		return nil, nil, usagef("give --ratio R, --minutes M or both")
	case *ratio < 0 || *minutes < 0:
		return nil, nil, usagef("the seeding ratio and minutes cannot be negative")
	}
	return r, m, nil
}

// Seed runs `lazyaria seed [--ratio R] [--minutes M] <job>...`: when a
// torrent stops seeding.
func Seed(ctx context.Context, args []string, out, errOut io.Writer) int {
	// The flags are checked before any connection, so bad usage exits 2
	// whether or not a daemon is reachable; jobAction parses them again.
	chk := newFlags("seed", out, errOut)
	cr, cm := seedFlags(chk)
	if _, err := parseArgs(chk, args); err != nil {
		return flagExit(err)
	}
	if _, _, err := seedValues(chk, cr, cm); err != nil {
		return fail(errOut, "seed", err)
	}
	var (
		fs      *flag.FlagSet
		ratio   *float64
		minutes *int
	)
	return jobAction(ctx, "seed", args, out, errOut, func(f *flag.FlagSet) {
		fs = f
		ratio, minutes = seedFlags(f)
	}, func(c *ipc.Client, ids []string) error {
		r, m, err := seedValues(fs, ratio, minutes)
		if err != nil {
			return err
		}
		return c.SetSeedLimits(ctx, ids, r, m)
	})
}
