package cli

import (
	"context"
	"flag"
	"io"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

// Seed runs `lazyaria seed [--ratio R] [--minutes M] <job>...`: when a
// torrent stops seeding.
func Seed(ctx context.Context, args []string, out, errOut io.Writer) int {
	var (
		fs      *flag.FlagSet
		ratio   float64
		minutes int
	)
	return jobAction(ctx, "seed", args, out, errOut, func(f *flag.FlagSet) {
		fs = f
		f.Float64Var(&ratio, "ratio", 0, "stop seeding at this share ratio (0 = no ratio target)")
		f.IntVar(&minutes, "minutes", 0, "stop seeding after this many minutes (0 = do not seed)")
	}, func(c *ipc.Client, ids []string) error {
		var r *float64
		var m *int
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "ratio":
				r = &ratio
			case "minutes":
				m = &minutes
			}
		})
		if r == nil && m == nil {
			return usagef("give --ratio R, --minutes M or both")
		}
		if ratio < 0 || minutes < 0 {
			return usagef("the seeding ratio and minutes cannot be negative")
		}
		return c.SetSeedLimits(ctx, ids, r, m)
	})
}
