//go:build e2e && linux

package e2e

import (
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
)

// TestQueueOrderAndLimit: one download runs at a time, in the order the
// queue holds, and moving a waiting download to the top starts it next.
// A paused-then-resumed download keeps its place instead of jumping the line.
func TestQueueOrderAndLimit(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"a.bin": payload(2<<20, 0x61),
		"b.bin": payload(2<<20, 0x62),
		"c.bin": payload(2<<20, 0x63),
	}
	srv := testutil.NewFaultServer(t, files)
	for name := range files {
		srv.SetGate(name, 0) // nothing finishes until its gate opens
	}
	e := newEnv(t, "max_concurrent = 1\n") // newEnv already opens [downloads]
	ids := e.add(srv.URL("a.bin", testutil.ModeOK), srv.URL("b.bin", testutil.ModeOK), srv.URL("c.bin", testutil.ModeOK))
	a, b, c := ids[0], ids[1], ids[2]

	active := func() (n int, first store.State) {
		for _, j := range e.jobs() {
			if j.State == store.Active {
				n++
				if first == "" {
					first = store.State(j.Name)
				}
			}
		}
		return n, first
	}
	e.waitState(a, 10*time.Second, store.Active)
	e.waitState(b, 10*time.Second, store.Queued)
	e.waitState(c, 10*time.Second, store.Queued)

	// While A runs, exactly one job is active at any moment.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if n, _ := active(); n > 1 {
			t.Fatalf("%d downloads active with max_concurrent = 1", n)
		}
		time.Sleep(200 * time.Millisecond)
	}

	// C jumps the queue: when A's gate opens, C starts before B.
	e.ok("move", c, "top")
	srv.SetGate("a.bin", -1)
	e.waitState(c, time.Minute, store.Active)
	if j := e.job(b); j.State != store.Queued {
		t.Fatalf("b is %s while c runs, want queued", j.State)
	}

	// Pausing and resuming b keeps it waiting behind c.
	e.ok("pause", b)
	e.ok("resume", b)
	if j := e.job(b); j.State != store.Queued {
		t.Fatalf("b is %s after pause and resume, want queued", j.State)
	}
	if j := e.job(c); j.State != store.Active {
		t.Fatalf("c is %s, want still active", j.State)
	}

	for name := range files {
		srv.SetGate(name, -1)
	}
	for id, name := range map[string]string{a: "a.bin", b: "b.bin", c: "c.bin"} {
		j := e.waitState(id, time.Minute, store.Done)
		checkFile(t, j, files[name])
	}
}
