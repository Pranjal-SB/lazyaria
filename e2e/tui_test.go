//go:build e2e && linux

package e2e

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
)

// screen wraps the TUI model to keep the last screen it drew; the
// program's output only carries the cells that changed.
type screen struct {
	tea.Model
	last *atomic.Pointer[string]
}

func (s screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := s.Model.Update(msg)
	return screen{m, s.last}, cmd
}

func (s screen) View() tea.View {
	v := s.Model.View()
	s.last.Store(&v.Content)
	return v
}

// drive is a TUI on a real daemon, with the screen it last drew.
type drive struct {
	*teatest.TestModel
	t    *testing.T
	last *atomic.Pointer[string]
}

// startTUI opens the terminal interface on e's daemon, which must run.
func startTUI(t *testing.T, e *env) drive {
	t.Helper()
	s, _, _, err := config.Load("", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.UI.FirstRun = false
	o := tui.Options{
		Settings: s,
		CrashDir: t.TempDir(),
		Prog:     "lazyaria",
		Dial: func(ctx context.Context) (tui.Daemon, error) {
			c, err := ipc.Connect(ctx, e.p, false, "")
			if err != nil {
				return nil, err
			}
			if _, _, err := c.Hello(ctx, false); err != nil {
				c.Close()
				return nil, err
			}
			return c, nil
		},
	}
	last := &atomic.Pointer[string]{}
	tm := teatest.NewTestModel(t, screen{tui.New(o), last}, teatest.WithInitialTermSize(120, 32))
	return drive{tm, t, last}
}

func (d drive) shown() string {
	if p := d.last.Load(); p != nil {
		return *p
	}
	return ""
}

// wait waits until every one of want is on screen.
func (d drive) wait(timeout time.Duration, want ...string) {
	d.t.Helper()
	waitFor(d.t, timeout, strings.Join(want, " and ")+" on screen", func() bool {
		for _, w := range want {
			if !strings.Contains(d.shown(), w) {
				return false
			}
		}
		return true
	})
}

// waitGone waits until gone is off the screen.
func (d drive) waitGone(timeout time.Duration, gone string) {
	d.t.Helper()
	waitFor(d.t, timeout, gone+" off the screen", func() bool { return !strings.Contains(d.shown(), gone) })
}

// press sends a key that types one character, such as "x" or "P".
func (d drive) press(k string) {
	d.Send(tea.KeyPressMsg{Code: []rune(k)[0], Text: k})
}

func (d drive) quit() {
	d.t.Helper()
	d.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	d.WaitFinished(d.t, teatest.WithFinalTimeout(5*time.Second))
}

// TestTUISmoke drives the terminal interface against a real daemon: paste
// a link, add it, watch it finish, remove it with the dialog's default
// and quit. The file stays; the job is gone.
func TestTUISmoke(t *testing.T) {
	e := newEnv(t, "")
	srv := testutil.NewFaultServer(t, map[string][]byte{"tui.bin": payload(2<<20, 0x71)})
	link := srv.URL("tui.bin", testutil.ModeOK)
	e.ok("status") // starts the daemon

	d := startTUI(t, e)
	d.wait(10*time.Second, "aria2 ok")
	d.Send(tea.PasteMsg{Content: "get this: " + link})
	d.wait(5*time.Second, "Add a download", link)
	d.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	d.wait(10*time.Second, "Added #1 tui.bin")
	d.wait(60*time.Second, "Finished 1")
	d.press("3")
	d.wait(5*time.Second, "✓", "tui.bin", "done")
	d.press("x")
	d.wait(5*time.Second, "Remove tui.bin?")
	d.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	d.wait(10*time.Second, "Finished downloads show up here.")
	d.quit()

	if _, err := os.Stat(filepath.Join(e.dl, "tui.bin")); err != nil {
		t.Fatalf("remove from the list took the file: %v", err)
	}
	if slices.ContainsFunc(e.jobs(), func(j *store.Job) bool { return j.Name == "tui.bin" && j.State != store.Removed }) {
		t.Fatal("the removed job is still in the list")
	}
}

// TestTUIActionsSmoke drives the newer keys against a real daemon: a
// speed limit, pause all and resume all, the filter and the settings
// screen. Each step is checked in the daemon, not only on screen.
func TestTUIActionsSmoke(t *testing.T) {
	// The server first, so its cleanup runs after the env's has stopped
	// aria2: closing it waits for the slow download's connection.
	srv := testutil.NewFaultServer(t, map[string][]byte{"act.bin": payload(8<<20, 0x72)})
	e := newEnv(t, fastPoll)
	id := e.addOne(srv.URL("act.bin", testutil.ModeSlow))
	e.waitRunning(id)

	d := startTUI(t, e)
	d.wait(10*time.Second, "aria2 ok", "act.bin")

	d.press("l")
	d.wait(5*time.Second, "Speed limit for #1 act.bin")
	d.Send(tea.PasteMsg{Content: "64K"})
	d.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	d.wait(10*time.Second, "#1 limited to")
	waitFor(t, 10*time.Second, "the job's limit", func() bool { return e.job(id).LimitDown == 64<<10 })

	d.press("P")
	d.wait(10*time.Second, "Paused all downloads")
	e.waitState(id, 10*time.Second, store.Paused)
	d.press("R")
	d.wait(10*time.Second, "Resumed all downloads")
	e.waitState(id, 10*time.Second, store.Active, store.Queued)

	d.press("/")
	d.Send(tea.PasteMsg{Content: "act"})
	d.wait(10*time.Second, `Results for "act" (1)`, "act.bin")
	d.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	d.waitGone(5*time.Second, "Results for")

	d.press(",")
	d.wait(10*time.Second, "Settings")
	// Go to the tab that has the switch, then move down until it is
	// selected; each press redraws.
	for range len(config.Schema()) {
		if strings.Contains(d.shown(), " paste_detection ") {
			break
		}
		before := d.shown()
		d.press("]")
		waitFor(t, 5*time.Second, "the next tab", func() bool { return d.shown() != before })
	}
	const row = "▌ paste_detection"
	for range len(config.Schema()) {
		if strings.Contains(d.shown(), row) {
			break
		}
		before := d.shown()
		d.press("j")
		waitFor(t, 5*time.Second, "the selection to move", func() bool { return d.shown() != before })
	}
	d.wait(time.Second, row)
	d.Send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	waitFor(t, 10*time.Second, "config get to show the override", func() bool {
		return strings.Contains(e.ok("config", "get", "ui.paste_detection"), "(override)")
	})
	d.quit()
}
