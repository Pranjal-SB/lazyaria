package tui

import (
	"fmt"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func mixedModel(t *testing.T, w, h int) Model {
	t.Helper()
	var jobs []*store.Job
	for i := range 12 {
		var j *store.Job
		switch i % 3 {
		case 0:
			j = job(int64(i), fmt.Sprintf("http%d", i), store.Active, daemon.ActPause, daemon.ActRefresh, daemon.ActOpen, daemon.ActRemove)
			j.Path = "/tmp/x"
		case 1:
			j = job(int64(i), fmt.Sprintf("tor%d", i), store.Active, daemon.ActPause, daemon.ActRemove)
			j.Kind = "torrent"
		default:
			j = job(int64(i), fmt.Sprintf("res%d", i), store.Active, daemon.ActResume, daemon.ActRemove)
		}
		jobs = append(jobs, j)
	}
	return connectedModel(t, w, h, newFakeDaemon(jobs...))
}

// The footer's height does not depend on the selected job, so the list
// does not move as the cursor does, nor when a job's actions change.
func TestFooterHeightIgnoresSelection(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {70, 20}} {
		m := mixedModel(t, sz[0], sz[1])
		want := m.layout()
		for i := range 11 {
			m = update(m, key("down"))
			l := m.layout()
			if l.list != want.list || l.footY != want.footY || len(l.hints) != len(want.hints) || l.visibleRows() != want.visibleRows() {
				t.Fatalf("%dx%d row %d: list %v footY %d rows %d, want %v %d %d", sz[0], sz[1], i, l.list, l.footY, len(l.hints), want.list, want.footY, len(want.hints))
			}
		}
		top := m.top[m.slot()]
		m.selected().Actions = []string{daemon.ActResume, daemon.ActRemove}
		m.syncSel()
		if l := m.layout(); l.list != want.list || m.top[m.slot()] != top {
			t.Fatalf("%dx%d: a change of actions moved the list", sz[0], sz[1])
		}
	}
}
