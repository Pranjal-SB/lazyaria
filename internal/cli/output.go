package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// writeJSON prints one indented JSON document.
func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// fmtValue shows a config value the way it is typed on the command line.
func fmtValue(v any) string {
	switch x := v.(type) {
	case string:
		if x == "" {
			return `""`
		}
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = fmt.Sprint(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return fmt.Sprint(v)
}

// printJobs writes the human job table.
func printJobs(out io.Writer, jobs []*store.Job, all bool) {
	if len(jobs) == 0 {
		if all {
			fmt.Fprintln(out, "no jobs")
		} else {
			fmt.Fprintf(out, "no active jobs; finished ones show with `%s list --all`\n", Prog)
		}
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tSTATE\tDONE\tSIZE\tNAME")
	for _, j := range jobs {
		done, size := "-", "-"
		if j.TotalBytes != nil && *j.TotalBytes > 0 {
			size = textutil.Bytes(*j.TotalBytes, false)
			if j.DoneBytes != nil {
				done = fmt.Sprintf("%d%%", *j.DoneBytes*100 / *j.TotalBytes)
			}
		}
		name := j.Name
		if j.State == store.Error && j.Label != "" {
			name += "  (" + j.Label + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", numRef(j), j.State, done, size, name)
	}
	tw.Flush()
}

// maskJobs hides credentials left in job links. The daemon already masks
// auth options and moves userinfo out of links; this covers older rows.
func maskJobs(jobs []*store.Job) {
	for _, j := range jobs {
		for i, u := range j.URIs {
			j.URIs[i] = textutil.MaskURL(u)
		}
		if j.Referrer != nil {
			r := textutil.MaskURL(*j.Referrer)
			j.Referrer = &r
		}
	}
}
