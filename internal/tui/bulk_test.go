package tui

import (
	"errors"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/supervisor"
)

func TestPauseAllCalls(t *testing.T) {
	d := actionDaemon()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("P"))
	waitCalls(t, d, "pause all")
	u.waitFor(t, fmtPausedOne)
	u.quit(t)
}

func TestResumeAllCalls(t *testing.T) {
	d := actionDaemon()
	d.fail = map[string]error{"ResumeAll": errors.New("the engine is not ready")}
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("R"))
	waitCalls(t, d, "resume all")
	u.waitFor(t, "the engine is not ready") // a failure shows the daemon's message
	u.quit(t)
}

// While the engine dot says aria2 failed, R restarts it instead.
func TestResumeAllRestartsFailedEngine(t *testing.T) {
	d := actionDaemon()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	d.ev <- daemon.Event{Type: "engine.state", Data: map[string]any{"phase": supervisor.PhaseFailed}}
	u.waitFor(t, textEngine+" "+supervisor.PhaseFailed)
	u.Send(key("R"))
	waitCalls(t, d, "restart engine")
	u.waitFor(t, textRestarting)
	u.quit(t)
}

func TestStopSeedingOnlyWhenAllowed(t *testing.T) {
	d := newFakeDaemon(
		job(1, "seed.iso", store.Seeding, daemon.ActStopSeeding, daemon.ActRemove),
		job(2, "old.iso", store.Done, daemon.ActRemove, daemon.ActOpen),
	)
	d.snap.Summary = daemon.Summary{Seeding: 1, Done: 1}
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("3"))
	u.Send(key("j")) // the finished job allows no stop
	u.Send(key("S"))
	noCalls(t, d)
	u.Send(key("k"))
	u.Send(key("S"))
	waitCalls(t, d, "stop seeding seed.iso")
	u.waitFor(t, "Stopped seeding seed.iso")
	u.quit(t)
}

func TestResumeAllCountsFromTheDaemonNotTheRows(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active, daemon.ActPause))
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.waitFor(t, "a.iso")
	d.snap.Jobs = []*store.Job{job(1, "a.iso", store.Paused, daemon.ActResume)}
	u.Send(key("R"))
	waitCalls(t, d, "resume all")
	u.waitFor(t, fmtResumedOne)
	u.quit(t)
}

func TestPauseAllResumeAllSayWhenNothingToDo(t *testing.T) {
	d := newFakeDaemon(job(3, "old.iso", store.Done, daemon.ActRemove, daemon.ActOpen))
	d.snap.Summary = daemon.Summary{Done: 1}
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("P"))
	u.waitFor(t, textNothingPause)
	u.Send(key("R"))
	u.waitFor(t, textNothingResume)
	if c := d.called(); len(c) > 0 {
		t.Fatalf("calls %q", c)
	}
	u.quit(t)
}
