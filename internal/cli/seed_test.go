package cli

import (
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

func TestSeed(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	code, out, errOut := run(t, Seed, "", "--ratio", "2", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out != "set seeding limits for #1\n" {
		t.Errorf("stdout %q", out)
	}
	if len(f.seeds) != 1 || f.seeds[0].ratio == nil || *f.seeds[0].ratio != 2 || f.seeds[0].minutes != nil {
		t.Fatalf("seeds %+v", f.seeds)
	}
}

func TestSeedUsage(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	for _, args := range [][]string{{"1"}, {"--minutes", "-1", "1"}, {"--ratio", "-0.5", "1"}, {"--ratio", "1"}} {
		if code, _, errOut := run(t, Seed, "", args...); code != 2 {
			t.Errorf("%v: exit %d, want 2: %s", args, code, errOut)
		}
	}
	if len(f.seeds) != 0 {
		t.Fatalf("bad input reached the daemon: %+v", f.seeds)
	}
}

func TestSeedRefusedExitsUsage(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	f.seedErr = &daemon.BadRequestError{Err: errString("#1 is not a torrent")}
	code, _, errOut := run(t, Seed, "", "--minutes", "5", "1")
	if code != 2 || !strings.Contains(errOut, "#1 is not a torrent") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
