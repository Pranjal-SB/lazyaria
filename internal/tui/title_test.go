package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

var titleSummary = daemon.Summary{Active: 3, Waiting: 2, Done: 7, Seeding: 1, Down: 2 * mib, Up: 512 * kib}

func TestWindowTitleFormat(t *testing.T) {
	for _, tc := range []struct {
		format string
		si     bool
		want   string
	}{
		{"lazyaria ↓ {down} · {active} active", false, "lazyaria ↓ 2.0 MiB/s · 3 active"},
		{"{up} {waiting} waiting {done} done", false, "512.0 KiB/s 2 waiting 7 done"},
		{"{down}", true, "2.1 MB/s"},
		{"{nope} {active", false, "{nope} {active"},
		{"", false, ""},
	} {
		if got := windowTitle(tc.format, titleSummary, tc.si); got != tc.want {
			t.Errorf("windowTitle(%q) = %q, want %q", tc.format, got, tc.want)
		}
	}
}

func TestWindowTitleOffAndDumb(t *testing.T) {
	m := sampleModel(t, 120, 32)
	if m.View().WindowTitle == "" {
		t.Fatal("no window title by default")
	}
	m.o.Settings.UI.WindowTitle = false
	if got := m.View().WindowTitle; got != "" {
		t.Fatalf("title %q with ui.window_title off", got)
	}
	m = update(sampleModel(t, 120, 32), tea.EnvMsg{"TERM=dumb"})
	if got := m.View().WindowTitle; got != "" {
		t.Fatalf("title %q on a dumb terminal", got)
	}
}

func TestWindowTitleStripsControls(t *testing.T) {
	got := windowTitle("a\x1b]0;evil\x07b\u009c{active}\n", titleSummary, false)
	if want := "a]0;evilb3"; got != want {
		t.Fatalf("title %q, want %q", got, want)
	}
}
