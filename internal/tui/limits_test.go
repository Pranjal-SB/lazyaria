package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func limitJob(num int64, name string) *store.Job {
	return job(num, name, store.Active, daemon.ActPause, daemon.ActRemove, daemon.ActLimit)
}

// submit presses enter and runs the call it makes, if any.
func submit(t *testing.T, m Model) Model {
	t.Helper()
	return press(t, m, key("enter"))
}

func TestGlobalLimitPrefilled(t *testing.T) {
	d := newFakeDaemon(limitJob(16, "a.iso"))
	d.config = []ipc.ConfigEntry{{Key: "limits.global_down", Value: "2097152"}, {Key: "limits.global_up", Value: "0"}, {Key: "ui.glyphs", Value: "nerd"}}
	m := press(t, connectedModel(t, 90, 30, d), key("L"))
	if !m.prompt.open() || m.prompt.title != titleGlobalLimit {
		t.Fatalf("L opened %+v", m.prompt)
	}
	if v := m.prompt.values(); !slices.Equal(v, []string{"2M", ""}) {
		t.Fatalf("prefilled %q, want 2M and empty", v)
	}
}

// The global limits arrive after a call; a menu opened meanwhile stays
// on its own, with no prompt under it.
func TestGlobalLimitNotUnderMenu(t *testing.T) {
	m := update(sampleModel(t, 120, 32), rightClick(10, 8))
	m = update(m, globalLimitsMsg{entries: []ipc.ConfigEntry{{Key: "limits.global_down", Value: "0"}}})
	if !m.menu.open() || m.prompt.open() {
		t.Fatalf("menu open %v, prompt open %v", m.menu.open(), m.prompt.open())
	}
}

func TestGlobalLimitCallsSetLimitEmptyID(t *testing.T) {
	d := newFakeDaemon(limitJob(16, "a.iso"))
	d.config = []ipc.ConfigEntry{{Key: "limits.global_down", Value: "0"}, {Key: "limits.global_up", Value: "0"}}
	m := press(t, connectedModel(t, 90, 30, d), key("L"))
	m = update(m, key("tab"), tea.PasteMsg{Content: "512K"})
	m = submit(t, m)
	waitCalls(t, d, "config list", "limit  0 524288")
	if m.prompt.open() || !strings.HasPrefix(m.toast.text, "All downloads limited to") {
		t.Fatalf("prompt open %v, toast %q", m.prompt.open(), m.toast.text)
	}
}

func TestJobLimitCallsSetLimit(t *testing.T) {
	d := newFakeDaemon(limitJob(16, "a.iso"))
	m := update(connectedModel(t, 90, 30, d), key("l"), tea.PasteMsg{Content: "2M"})
	m = submit(t, m)
	waitCalls(t, d, "limit a.iso 2097152 0")
	if m.toast.text != "#16 limited to 2.0 MiB/s down" {
		t.Fatalf("toast %q", m.toast.text)
	}
}

// Limits are typed in 1024 steps, so the toast and details say them in
// the same units, whatever ui.units shows elsewhere.
func TestLimitToastInInputUnits(t *testing.T) {
	d := newFakeDaemon(limitJob(16, "a.iso"))
	m := connectedModel(t, 90, 30, d)
	m.o.Settings.UI.Units = "si"
	m = submit(t, update(m, key("l"), tea.PasteMsg{Content: "2M"}))
	if m.toast.text != "#16 limited to 2.0 MiB/s down" {
		t.Fatalf("toast %q", m.toast.text)
	}
	j := limitJob(16, "a.iso")
	j.LimitDown = 2 << 20
	if s := renderDetails(NewTheme("unicode"), daemon.Details{Job: j}, detailOpts{width: 60, si: true}); !strings.Contains(s, "Speed limit 2.0 MiB/s down") {
		t.Fatalf("details:\n%s", s)
	}
}

func TestLimitBelowOneByteRejected(t *testing.T) {
	d := newFakeDaemon(limitJob(16, "a.iso"))
	m := submit(t, update(connectedModel(t, 90, 30, d), key("l"), tea.PasteMsg{Content: "0.5"}))
	if !m.prompt.open() || m.prompt.err == "" {
		t.Fatalf("prompt open %v, error %q", m.prompt.open(), m.prompt.err)
	}
	noCalls(t, d)
}

func TestJobLimitKeepsCapturedJob(t *testing.T) {
	a, b := limitJob(1, "a.iso"), limitJob(2, "b.iso")
	d := newFakeDaemon(a, b)
	m := update(connectedModel(t, 90, 30, d), key("l"))
	paused := *a
	paused.State = store.Paused
	m = update(m, snapshotMsg{limit: 200, snap: daemon.Snapshot{Seq: 2, Jobs: []*store.Job{b, &paused}}})
	if m.selected().ID != "b.iso" {
		t.Fatalf("selected %s; the test needs b under the selection", m.selected().ID)
	}
	submit(t, update(m, tea.PasteMsg{Content: "1M"}))
	waitCalls(t, d, "limit a.iso 1048576 0")
}

func TestLimitParseErrorNoCall(t *testing.T) {
	d := newFakeDaemon(limitJob(16, "a.iso"))
	m := submit(t, update(connectedModel(t, 90, 30, d), key("l"), tea.PasteMsg{Content: "fast"}))
	if !m.prompt.open() || !strings.Contains(m.prompt.err, "invalid size") {
		t.Fatalf("prompt open %v, error %q", m.prompt.open(), m.prompt.err)
	}
	noCalls(t, d)
}

func TestLimitEmptyMeansUnlimited(t *testing.T) {
	j := limitJob(16, "a.iso")
	j.LimitDown, j.LimitUp = 1<<20, 0
	d := newFakeDaemon(j)
	m := update(connectedModel(t, 90, 30, d), key("l"))
	if v := m.prompt.values(); !slices.Equal(v, []string{"1M", ""}) {
		t.Fatalf("prefilled %q, want 1M and empty", v)
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace})
	m = submit(t, m)
	waitCalls(t, d, "limit a.iso 0 0")
	if m.toast.text != "#16: no speed limit" {
		t.Fatalf("toast %q", m.toast.text)
	}
}

func TestLimitNotOfferedForDone(t *testing.T) {
	d := newFakeDaemon(job(9, "old.iso", store.Done, daemon.ActRemove, daemon.ActOpen))
	d.snap.Summary = daemon.Summary{Done: 1}
	if m := update(connectedModel(t, 90, 30, d), key("3"), key("l")); m.prompt.open() {
		t.Fatal("l opened a prompt for a finished download")
	}
}

func TestDetailsShowSpeedLimit(t *testing.T) {
	j := limitJob(16, "a.iso")
	j.LimitDown, j.LimitUp = 2<<20, 512<<10
	s := renderDetails(NewTheme("unicode"), daemon.Details{Job: j}, detailOpts{width: 60})
	if !strings.Contains(s, "Speed limit 2.0 MiB/s down, 512.0 KiB/s up") {
		t.Fatalf("details:\n%s", s)
	}
}

func TestLimitGolden(t *testing.T) {
	tc := goldenCase{name: "limit_120x32_ansi", w: 120, h: 32, d: sampleDaemon(), keys: []tea.Msg{key("l")}, profile: colorprofile.ANSI}
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}
