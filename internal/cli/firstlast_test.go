package cli

import (
	"strings"
	"testing"
)

func TestFirstLast(t *testing.T) {
	for _, tc := range []struct {
		arg  string
		on   bool
		want string
	}{{"on", true, "first and last pieces first: on for #1\n"}, {"off", false, "first and last pieces first: off for #1\n"}} {
		f := startFake(t)
		f.jobs = sampleJobs()
		code, out, errOut := run(t, FirstLast, "", "1", tc.arg)
		if code != 0 || out != tc.want {
			t.Fatalf("%s: exit %d stdout %q stderr %q", tc.arg, code, out, errOut)
		}
		if len(f.firstLast) != 1 || f.firstLast[0].on != tc.on || len(f.firstLast[0].ids) != 1 {
			t.Fatalf("%s: calls %+v", tc.arg, f.firstLast)
		}
	}
}

func TestFirstLastUsage(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	for _, args := range [][]string{{"3"}, {"3", "maybe"}} {
		code, _, errOut := run(t, FirstLast, "", args...)
		if code != 2 || !strings.Contains(errOut, "first-last <job>... on|off") {
			t.Errorf("%v: exit %d, want 2 with the usage: %s", args, code, errOut)
		}
	}
	if len(f.firstLast) != 0 {
		t.Fatalf("bad input reached the daemon: %+v", f.firstLast)
	}
}
