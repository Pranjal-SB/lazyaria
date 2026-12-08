package tui

import (
	"slices"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// moveDaemon serves a running download and a waiting one.
func moveDaemon() *fakeDaemon {
	return newFakeDaemon(
		job(1, "run.iso", store.Active, daemon.ActPause, daemon.ActRemove),
		job(2, "held.iso", store.Queued, daemon.ActPause, daemon.ActMove, daemon.ActRemove),
	)
}

func TestMoveKeysCallMove(t *testing.T) {
	for _, tc := range []struct{ k, to string }{{"T", "top"}, {"+", "up"}, {"-", "down"}, {"B", "bottom"}} {
		d := moveDaemon()
		u := startTUI(t, options(t, d), 120, 32)
		u.waitFor(t, "aria2")
		u.Send(key("2")) // the Waiting tab selects held.iso
		u.Send(key(tc.k))
		waitCalls(t, d, "move held.iso "+tc.to)
		u.quit(t)
	}
}

func TestMoveSkippedToast(t *testing.T) {
	d := moveDaemon()
	d.move = func(ids []string, to string) daemon.MoveResult {
		return daemon.MoveResult{Skipped: ids}
	}
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, "aria2")
	u.Send(key("2"))
	u.Send(key("T"))
	u.waitFor(t, textMoveNotWaiting)
	u.quit(t)
}

func TestMoveMenuItemsFollowActions(t *testing.T) {
	m := New(options(t))
	held := job(2, "held.iso", store.Queued, daemon.ActPause, daemon.ActMove, daemon.ActRemove)
	items := m.menuItems(held)
	var labels []string
	for _, it := range items {
		if it.action == actMoveTop || it.action == actMoveUp || it.action == actMoveDown || it.action == actMoveBottom {
			if it.key != m.keyFor(it.action) {
				t.Errorf("%s shows key %q, want %q", it.action, it.key, m.keyFor(it.action))
			}
		}
		labels = append(labels, it.label)
	}
	want := []string{menuPause, menuMoveTop, menuMoveUp, menuMoveDown, menuMoveBottom, menuRemove}
	if !slices.Equal(labels, want) {
		t.Fatalf("a waiting job offers %q, want %q", labels, want)
	}
	run := job(1, "run.iso", store.Active, daemon.ActPause, daemon.ActRemove)
	if got := menuLabels(m.menuItems(run)); slices.Contains(got, menuMoveTop) {
		t.Fatalf("a running job offers the move menu: %q", got)
	}
}

func TestMoveKeepsSelection(t *testing.T) {
	a := job(1, "a.iso", store.Queued, daemon.ActMove, daemon.ActPause)
	b := job(2, "b.iso", store.Queued, daemon.ActMove, daemon.ActPause)
	c := job(3, "c.iso", store.Queued, daemon.ActMove, daemon.ActPause)
	d := newFakeDaemon(a, b, c)
	m := connectedModel(t, 120, 32, d)
	m = update(m, key("2"))       // the Waiting tab selects a.iso
	mm, cmd := m.Update(key("T")) // move the selected job to the top
	m = mm.(Model)
	if cmd == nil {
		t.Fatal("T ran nothing")
	}
	res, ok := cmd().(moveMsg)
	if !ok {
		t.Fatalf("T produced %T, want a move reply", cmd)
	}
	m = update(m, res)
	// The next snapshot lists the moved job last; the selection follows it.
	m = update(m, snapshotMsg{limit: 200, snap: daemon.Snapshot{Seq: 2,
		Jobs: []*store.Job{b, c, a}}})
	if m.selectedID() != a.ID {
		t.Fatalf("selected %q, want the moved job", m.selectedID())
	}
}
