package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func moveJobs() []*store.Job {
	js := sampleJobs()
	for _, n := range []int64{3, 5, 7} {
		js = append(js, &store.Job{ID: fmt.Sprintf("01JC000000000000000000000%d", n), Num: n, Kind: "http",
			State: store.Queued, Name: fmt.Sprintf("f%d.bin", n), URIs: []string{"https://example.com/f.bin"}})
	}
	return js
}

func TestMove(t *testing.T) {
	f := startFake(t)
	f.jobs = moveJobs()
	var ids []string
	for _, j := range f.jobs {
		if j.Num == 3 || j.Num == 5 || j.Num == 7 {
			ids = append(ids, j.ID)
		}
	}
	f.moveResult = daemon.MoveResult{Moved: []string{ids[0], ids[1]}, Skipped: []string{ids[2]}}
	code, out, errOut := run(t, Move, "", "3", "5", "7", "top")
	if code != 1 || !strings.HasPrefix(errOut, "lazyaria move: #7") {
		t.Fatalf("exit %d: %s; want 1 naming #7", code, errOut)
	}
	if want := "moved #3 to the top\nmoved #5 to the top\n"; out != want {
		t.Fatalf("stdout %q, want %q", out, want)
	}
	if len(f.moves) != 1 || !slices.Equal(f.moves[0].ids, ids) || f.moves[0].to != "top" {
		t.Fatalf("calls %+v", f.moves)
	}
}

func TestMoveDirections(t *testing.T) {
	for _, tc := range []struct{ to, want string }{
		{"top", "moved #3 to the top\n"},
		{"up", "moved #3 up one\n"},
		{"down", "moved #3 down one\n"},
		{"bottom", "moved #3 to the bottom\n"},
	} {
		f := startFake(t)
		f.jobs = moveJobs()
		f.moveResult = daemon.MoveResult{Moved: []string{"01JC0000000000000000000003"}}
		code, out, errOut := run(t, Move, "", "3", tc.to)
		if code != 0 || out != tc.want {
			t.Fatalf("%s: exit %d stdout %q stderr %q", tc.to, code, out, errOut)
		}
	}
}

func TestMoveUsage(t *testing.T) {
	f := startFake(t)
	f.jobs = moveJobs()
	for _, args := range [][]string{{"3"}, {"3", "left"}} {
		code, _, errOut := run(t, Move, "", args...)
		if code != 2 || !strings.Contains(errOut, "move <job>... top|up|down|bottom") {
			t.Errorf("%v: exit %d, want 2 with the usage: %s", args, code, errOut)
		}
	}
	if len(f.moves) != 0 {
		t.Fatalf("bad input reached the daemon: %+v", f.moves)
	}
}
