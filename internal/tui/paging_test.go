package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// pageDaemon returns the first limit jobs, as the daemon's ordered
// snapshot does, records each limit and returns the error scripted for "List".
type pageDaemon struct{ *fakeDaemon }

func (d pageDaemon) List(ctx context.Context, history bool, limit int, ids ...string) (ipc.SnapshotResult, error) {
	if err := d.do("List", fmt.Sprintf("list %d", limit)); err != nil {
		return ipc.SnapshotResult{}, err
	}
	s, err := d.fakeDaemon.List(ctx, history, limit, ids...)
	s.Jobs = s.Jobs[:min(limit, len(s.Jobs))]
	return s, err
}

// pageModel is connected to a daemon with n finished jobs, showing the
// Finished tab, with no details pane so no ticks run.
func pageModel(t *testing.T, n int) (Model, pageDaemon) {
	t.Helper()
	f := newFakeDaemon()
	for i := range n {
		f.snap.Jobs = append(f.snap.Jobs, job(int64(i+1), fmt.Sprintf("done-%03d", i), store.Done))
	}
	f.snap.Summary = daemon.Summary{Done: n}
	d := pageDaemon{f}
	o := options(t)
	o.Settings.UI.DetailsPosition = "hidden"
	snap, _ := d.List(context.Background(), true, o.Settings.History.ListLimit)
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: d, snap: snap}, key("3"))
	return m, d
}

// snapshots runs cmd and the commands it batches, and returns the
// snapshot replies among their messages.
func snapshots(cmd tea.Cmd) (out []tea.Msg) {
	if cmd == nil {
		return nil
	}
	switch v := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range v {
			out = append(out, snapshots(c)...)
		}
	case snapshotMsg:
		out = append(out, v)
	}
	return out
}

func lists(d pageDaemon) []string {
	return slices.DeleteFunc(d.called(), func(c string) bool { return !strings.HasPrefix(c, "list ") })
}

func TestLoadMoreNearEnd(t *testing.T) {
	m, d := pageModel(t, 450)
	for range 3 {
		var cmd tea.Cmd
		m, cmd = step(m, key("G"))
		m = update(m, snapshots(cmd)...)
	}
	if got := lists(d); !slices.Equal(got, []string{"list 200", "list 400", "list 600"}) {
		t.Fatalf("snapshot limits %q", got)
	}
	if n := len(m.rows()); n != 450 {
		t.Fatalf("%d rows loaded, want all 450", n)
	}
}

func TestNoLoadAwayFromEnd(t *testing.T) {
	m, d := pageModel(t, 450)
	_, cmd := step(m, key("j"))
	if msgs := snapshots(cmd); len(msgs) != 0 || len(lists(d)) != 1 {
		t.Fatalf("moving near the top loaded more: %q", lists(d))
	}
}

func TestNoLoadWhenAllLoaded(t *testing.T) {
	m, d := pageModel(t, 150)
	_, cmd := step(m, key("G"))
	if msgs := snapshots(cmd); len(msgs) != 0 || len(lists(d)) != 1 {
		t.Fatalf("loaded more with everything loaded: %q", lists(d))
	}
}

func TestOneLoadInFlight(t *testing.T) {
	m, d := pageModel(t, 450)
	m, first := step(m, key("G"))
	if !strings.Contains(m.listTitle(), textLoadingMore) {
		t.Fatalf("title %q does not say it is loading", m.listTitle())
	}
	m, again := step(m, key("k"))
	_, again2 := step(m, key("G"))
	if len(snapshots(again))+len(snapshots(again2)) != 0 {
		t.Fatalf("a second load started: %q", lists(d))
	}
	if len(snapshots(first)) != 1 {
		t.Fatal("the first load did not run")
	}
}

// A reply asked before the limit grew would drop the loaded pages.
func TestOlderLimitSnapshotDropped(t *testing.T) {
	m, d := pageModel(t, 450)
	small, _ := d.List(context.Background(), true, 200)
	m, cmd := step(m, key("G"))
	m = update(m, snapshots(cmd)...)
	m = update(m, snapshotMsg{gen: m.gen, snap: small, limit: 200})
	if n := len(m.rows()); n != 400 {
		t.Fatalf("%d rows after an older reply, want 400", n)
	}
}

// A page that failed to load is asked for again on the next move, not
// in a loop, and not skipped.
func TestFailedLoadRetriesOnMove(t *testing.T) {
	m, d := pageModel(t, 450)
	d.fail = map[string]error{"List": errors.New("boom")}
	m, cmd := step(m, key("G"))
	msgs := snapshots(cmd)
	if len(msgs) != 1 {
		t.Fatalf("%d replies, want the failed one", len(msgs))
	}
	m, again := step(m, msgs[0])
	if m.limit() != 200 || m.loadingMore || len(snapshots(again)) != 0 {
		t.Fatalf("after a failed load: limit %d, loading %v, calls %q", m.limit(), m.loadingMore, lists(d))
	}
	d.fail = nil
	m, cmd = step(m, key("G"))
	m = update(m, snapshots(cmd)...)
	if got := lists(d); len(m.rows()) != 400 || got[len(got)-1] != "list 400" {
		t.Fatalf("%d rows, calls %q; want the page asked for again", len(m.rows()), got)
	}
}

func TestLoadMoreKeepsSelection(t *testing.T) {
	m, _ := pageModel(t, 450)
	m, cmd := step(m, key("G"))
	want := m.selectedID()
	m = update(m, snapshots(cmd)...)
	if got := m.selectedID(); got != want || len(m.rows()) != 400 {
		t.Fatalf("selected %q of %d rows, want %q", got, len(m.rows()), want)
	}
}

func TestTabCountsFromSummary(t *testing.T) {
	m, _ := pageModel(t, 450)
	line, _, _ := m.tabsLine(120)
	if len(m.rows()) != 200 || !strings.Contains(line, tabFinished+" 450") {
		t.Fatalf("%d rows loaded, tabs %q: want the count from the summary", len(m.rows()), line)
	}
}
