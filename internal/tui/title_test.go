package tui

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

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

// runToQuit runs the TUI on a buffer until q, with TERM set to term.
func runToQuit(t *testing.T, term string, set func(o *Options)) string {
	t.Setenv("TERM", term)
	o := options(t)
	if set != nil {
		set(&o)
	}
	in, keys := io.Pipe()
	out := &lockedBuf{}
	o.Output = out
	o.Program = []tea.ProgramOption{tea.WithInput(in), tea.WithoutSignals(), tea.WithWindowSize(80, 24)}
	done := make(chan error, 1)
	go func() { _, err := Run(context.Background(), o); done <- err }()
	go keys.Write([]byte("q"))
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after q")
	}
	keys.Close()
	return out.String()
}

// The terminal's own title comes back on exit: it is saved before the
// first title is set and restored after the program clears its own.
func TestWindowTitleRestoredOnExit(t *testing.T) {
	out := runToQuit(t, "xterm-256color", nil)
	push, pop := strings.Index(out, titlePush), strings.LastIndex(out, titlePop)
	first, last := strings.Index(out, "\x1b]2;"), strings.LastIndex(out, "\x1b]2;")
	if push != 0 || first < 0 || !(push < first && last < pop) || !strings.HasSuffix(out, titlePop) {
		t.Fatalf("push at %d, titles %d..%d, pop at %d in %q", push, first, last, pop, out)
	}
}

func TestWindowTitleNotSavedWhenOff(t *testing.T) {
	for name, out := range map[string]string{
		"dumb": runToQuit(t, "dumb", nil),
		"off":  runToQuit(t, "xterm-256color", func(o *Options) { o.Settings.UI.WindowTitle = false }),
	} {
		if strings.Contains(out, titlePush) || strings.Contains(out, titlePop) {
			t.Errorf("%s: the title was saved or restored: %q", name, out)
		}
	}
}
