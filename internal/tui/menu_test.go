package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func rightClick(x, y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight} }

func menuLabels(items []menuItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.label)
	}
	return out
}

func TestRightClickOpensMenuAtPointer(t *testing.T) {
	m := update(sampleModel(t, 120, 32), rightClick(10, 8)) // the second job's first line
	if j := m.selected(); j == nil || j.Name != "conference-talk-1080p.mkv" {
		t.Fatalf("selected %v after a right click on the second row", j)
	}
	if m.menu.jobID != "conference-talk-1080p.mkv" {
		t.Fatalf("menu %+v", m.menu)
	}
	c := m.compose()
	if kind, id := hit(c, 10, 8); kind != "menu" || id != "" {
		t.Fatalf("at the pointer: %s:%s, want the menu's corner", kind, id)
	}
	if kind, id := hit(c, 11, 9); kind != "menu" || id != actToggle {
		t.Fatalf("under the corner: %s:%s, want the first item", kind, id)
	}
}

// A filter result can be an old download the loaded list does not hold.
func TestMenuOnFilterResultNotLoaded(t *testing.T) {
	m := sampleModel(t, 120, 32)
	old := job(3, "old.iso", store.Done, daemon.ActRemove)
	m.filter.on, m.filter.query, m.filter.results = true, "old", []*store.Job{old}
	m, _ = m.rightClick("row", old.ID, 10, 6)
	if m.menu.jobID != old.ID {
		t.Fatalf("menu %+v on a result not in the loaded list", m.menu)
	}
}

func TestNoMenuOverSettingsOrFirstRun(t *testing.T) {
	m := sampleModel(t, 120, 32)
	set := m
	set.set = settingsScreen{open: true}
	news, _ := m.openWhatsNew()
	for name, s := range map[string]Model{"settings": set, "first run": m.openFirstRun(firstRunListMsg{}), "what's new": news} {
		if s, _ = s.rightClick("row", "conference-talk-1080p.mkv", 10, 8); s.menu.open() {
			t.Fatalf("a right click opened the menu over the %s screen", name)
		}
	}
}

func TestMenuClampedAtEdge(t *testing.T) {
	m := update(sampleModel(t, 90, 30), rightClick(88, 5))
	if !m.menu.open() {
		t.Fatal("no menu")
	}
	for _, y := range []int{5, 29} {
		m.menu.y = y
		ls := m.menuLayers(m.layout())
		if l := ls[0]; l.GetX() < 0 || l.GetY() < 0 || l.GetX()+l.Width() > 90 || l.GetY()+l.Height() > 30 {
			t.Fatalf("menu at %d,%d size %dx%d leaves the 90x30 screen", l.GetX(), l.GetY(), l.Width(), l.Height())
		}
	}
}

func TestMenuItemsFollowActions(t *testing.T) {
	jobs := sampleJobs()
	done := jobs[len(jobs)-1]
	done.Path = "/home/me/Downloads/paper.pdf"
	if got := menuLabels(Model{}.menuItems(done)); !slices.Equal(got, []string{menuOpen, menuCopyLink, menuCopyPath, menuRemove}) {
		t.Fatalf("a finished job offers %q", got)
	}
	tor := job(3, "t", store.Active, daemon.ActPause, daemon.ActRemove, daemon.ActOpenFolder, daemon.ActLimit)
	tor.Kind, tor.Dir = "torrent", "/dl" // a torrent file: no link
	if got := menuLabels(Model{}.menuItems(tor)); !slices.Equal(got, []string{menuPause, menuOpenFolder, menuCopyPath, menuLimit, menuRemove}) {
		t.Fatalf("a torrent file offers %q", got)
	}
	failed := jobs[0]
	if got := menuLabels(Model{}.menuItems(failed)); !slices.Equal(got, []string{menuResume, menuRefresh, menuCopyLink, menuCopyPath, menuLimit, menuRemove}) {
		t.Fatalf("a failed job offers %q", got)
	}
}

// The menu acts on the job it was opened on, even after it left the
// selection, and does what its item said: Pause never resumes.
func TestMenuActsOnCapturedJob(t *testing.T) {
	a := job(1, "a.iso", store.Active, daemon.ActPause, daemon.ActRemove)
	b := job(2, "b.iso", store.Active, daemon.ActPause, daemon.ActRemove)
	d := newFakeDaemon(a, b)
	m := update(connectedModel(t, 90, 30, d), rightClick(10, 8))
	if m.menu.jobID != "b.iso" {
		t.Fatalf("menu on %q", m.menu.jobID)
	}
	paused := *b
	paused.State, paused.Actions = store.Paused, []string{daemon.ActResume, daemon.ActRemove}
	m = update(m, snapshotMsg{limit: 200, snap: daemon.Snapshot{Seq: 2, Jobs: []*store.Job{a, &paused}}})
	if m.selected().ID != "a.iso" {
		t.Fatalf("selected %s; the test needs a under the selection", m.selected().ID)
	}
	_, cmd := m.Update(key("enter"))
	if cmd == nil {
		t.Fatal("enter made no call")
	}
	cmd()
	waitCalls(t, d, "pause b.iso") // what the menu said, never the opposite
}

func TestMenuClickOutsideCloses(t *testing.T) {
	m := sampleModel(t, 120, 32)
	m = update(m, rightClick(10, 8), tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	if m.menu.open() {
		t.Fatal("a click outside left the menu open")
	}
	if c := m.d.(*fakeDaemon).called(); len(c) > 0 {
		t.Fatalf("calls %v", c)
	}
}

func TestMenuKeys(t *testing.T) {
	m := update(sampleModel(t, 120, 32), rightClick(10, 8), key("esc"))
	if m.menu.open() {
		t.Fatal("esc left the menu open")
	}
	m = update(m, rightClick(10, 8), tea.KeyPressMsg{Code: tea.KeyDown}, key("enter"))
	if m.menu.open() || !m.prompt.open() || m.prompt.act != actRefresh || m.prompt.jobID != "conference-talk-1080p.mkv" {
		t.Fatalf("down and enter: menu open %v, prompt %q on %q", m.menu.open(), m.prompt.act, m.prompt.jobID)
	}

	// A click counts once the pointer has left the cell that opened it.
	m = update(sampleModel(t, 120, 32), rightClick(10, 8))
	m.menu.openAt = [2]int{11, 10} // the second item's cell
	if m = click(m, 11, 10); !m.menu.open() {
		t.Fatal("the click that opened the menu pressed an item")
	}
	m = update(m, tea.MouseMotionMsg{X: 12, Y: 10})
	if m = click(m, 11, 10); m.menu.open() || m.prompt.act != actRefresh {
		t.Fatalf("a click on Refresh link: menu open %v, prompt %q", m.menu.open(), m.prompt.act)
	}
}

func TestMenuGolden(t *testing.T) {
	tc := goldenCase{name: "menu_120x32_ansi", w: 120, h: 32, d: sampleDaemon(), keys: []tea.Msg{rightClick(10, 8)}, profile: colorprofile.ANSI}
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}

// clockModel is openModel with a clock the test moves.
func clockModel(t *testing.T, r *execRecorder, now *time.Time, j *store.Job) Model {
	t.Helper()
	return openModel(t, r, func(o *Options) { o.Now = func() time.Time { return *now } }, j)
}

func TestDoubleClickOpensFinished(t *testing.T) {
	j, _ := finishedFile(t, "paper.pdf", 0o644)
	now := goldenNow
	var r execRecorder
	m := clockModel(t, &r, &now, j)
	m = click(m, 10, 5)
	now = now.Add(300 * time.Millisecond)
	r2, cmd := m.Update(tea.MouseClickMsg{X: 10, Y: 5, Button: tea.MouseLeft})
	if cmd == nil {
		t.Fatal("a double click did nothing")
	}
	update(r2.(Model), cmd())
	if want := [][]string{{"xdg-open", j.Path}}; !slices.EqualFunc(r.args, want, slices.Equal) {
		t.Fatalf("ran %q, want %q", r.args, want)
	}
}

func TestSlowSecondClickOnlySelects(t *testing.T) {
	j, _ := finishedFile(t, "paper.pdf", 0o644)
	now := goldenNow
	var r execRecorder
	m := clockModel(t, &r, &now, j)
	m = click(m, 10, 5)
	now = now.Add(time.Duration(m.o.Settings.UI.DoubleClickMS+1) * time.Millisecond)
	if _, cmd := m.Update(tea.MouseClickMsg{X: 10, Y: 5, Button: tea.MouseLeft}); cmd != nil || len(r.args) > 0 {
		t.Fatalf("a slow second click ran %q", r.args)
	}

	// A double click on a download that is not finished opens its
	// details on a narrow screen; it never pauses it.
	d := actionDaemon()
	m = connectedModel(t, 90, 30, d)
	m.o.Now = func() time.Time { return now }
	if m = click(click(m, 10, 5), 10, 5); !m.showDetails {
		t.Fatal("a double click on a running download did not open its details")
	}
	noCalls(t, d)
}
