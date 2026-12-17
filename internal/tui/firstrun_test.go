package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// firstRunOptions is a first start: ui.first_run on, and a reload that
// sees what the screen saved.
func firstRunOptions(t *testing.T, ds ...Daemon) Options {
	o := options(t, ds...)
	o.Settings.UI.FirstRun = true
	o.Settings.Video.YtdlpPath = "/nonexistent/yt-dlp" // none found, on every machine
	reloadTo(&o, func(s *config.Settings) { s.UI.FirstRun = false })
	return o
}

func TestFirstRunShownOnce(t *testing.T) {
	d1 := newFakeDaemon(job(1, "a.iso", store.Active))
	d2 := newFakeDaemon(job(2, "b.iso", store.Active))
	o := firstRunOptions(t, d1, d2)
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, labelCheckUpdates)
	u.Send(key("enter"))
	waitCalls(t, d1, "config list", "config set ui.first_run false")
	configChanged(d1)
	waitFor(t, "the screen to close", func() bool { return !strings.Contains(u.screen(), labelCheckUpdates) })
	close(d1.ev) // a new daemon, a new connect
	u.waitFor(t, "b.iso")
	m := u.quit(t)
	if m.first.open || m.o.Settings.UI.FirstRun {
		t.Fatalf("after start: open %v, first_run %v", m.first.open, m.o.Settings.UI.FirstRun)
	}
}

// Enter keeps every choice as it was shown; only changed ones are saved,
// and ui.first_run last but one: start with login restarts the daemon.
func TestFirstRunSavesChangedOnly(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := firstRunOptions(t, d)
	var login atomic.Int32
	o.StartAtLogin = func(context.Context) error { login.Add(1); return nil }
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, labelCheckUpdates)
	// From Start, back up to the glyphs, the mouse, start with login and
	// the update check, changing each.
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // glyphs: unicode, from auto
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(key("space")) // start with login
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(key("space")) // updates.check off
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	u.Send(key("x")) // downloads.dir /dx
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set downloads.dir /dx", "config set updates.check false",
		"config set ui.glyphs unicode", "config set ui.first_run false")
	waitFor(t, "start with login", func() bool { return login.Load() == 1 })
	u.waitFor(t, textLoginOn)
	u.quit(t)
}

func TestFirstRunEscSkips(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := firstRunOptions(t, d)
	o.StartAtLogin = func(context.Context) error { t.Error("esc set up start with login"); return nil }
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, labelCheckUpdates)
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // a change esc drops
	u.Send(key("esc"))
	waitCalls(t, d, "config list", "config set ui.first_run false")
	waitFor(t, "the screen to close", func() bool { return !strings.Contains(u.screen(), labelCheckUpdates) })
	u.quit(t)
}

func TestFirstRunNotShownWhenOff(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, "a.iso")
	if m := u.quit(t); m.first.open || strings.Contains(m.View().Content, labelCheckUpdates) {
		t.Fatal("the first-run screen opened with ui.first_run off")
	}
	if c := d.called(); len(c) > 0 {
		t.Fatalf("calls %q", c)
	}
}

// setup opens the screen again; saving it leaves ui.first_run alone.
func TestSetupReopens(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := options(t, d)
	o.Setup = true
	o.Settings.Video.YtdlpPath = "/nonexistent/yt-dlp"
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, labelCheckUpdates)
	u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	u.Send(tea.KeyPressMsg{Code: tea.KeyLeft}) // glyphs: nerd
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set ui.glyphs nerd")
	u.quit(t)
}

// A value the daemon refuses keeps the screen open, saying why.
func TestFirstRunShowsRefusal(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	d.fail = map[string]error{"ConfigSet": errors.New("downloads.dir: not an absolute path")}
	o := firstRunOptions(t, d)
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, labelCheckUpdates)
	u.Send(key("enter"))
	u.waitFor(t, "not an absolute path")
	if m := u.quit(t); !m.first.open || m.first.busy {
		t.Fatal("a refused save closed the screen or left it busy")
	}
}

// No service manager: no start-with-login choice.
func TestFirstRunHidesLoginWithoutService(t *testing.T) {
	m := update(New(firstRunOptions(t)), tea.WindowSizeMsg{Width: 120, Height: 32},
		connectedMsg{d: newFakeDaemon()}, firstRunListMsg{})
	if !m.first.open || strings.Contains(m.View().Content, labelStartAtLogin) {
		t.Fatal("start with login offered without a way to set it up")
	}
	m.first.move(1) // Start, wrapping to the folder
	for range frStops {
		if m.first.move(1); m.first.focus == frLogin {
			t.Fatal("tab reached the hidden choice")
		}
	}
}

// The boxes start from what the daemon has, so setup shows a choice made before.
func TestFirstRunShowsDaemonValues(t *testing.T) {
	es := []ipc.ConfigEntry{{Key: "updates.auto", Value: false}, {Key: "updates.check", Value: true}}
	m := update(New(firstRunOptions(t)), tea.WindowSizeMsg{Width: 120, Height: 32},
		connectedMsg{d: newFakeDaemon()}, firstRunListMsg{es: es})
	if !m.first.boxes[0].Checked || m.first.boxes[1].Checked {
		t.Fatalf("boxes %v, want check on and auto off", m.first.boxes)
	}
}

// Every choice can be made with the mouse too.
func TestFirstRunClicks(t *testing.T) {
	o := firstRunOptions(t)
	o.StartAtLogin = func(context.Context) error { return nil }
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: newFakeDaemon()}, firstRunListMsg{})
	at := func(id string) (int, int) {
		t.Helper()
		for _, l := range m.layers() {
			if l.GetID() == layerModal+id {
				return l.GetX(), l.GetY()
			}
		}
		t.Fatalf("no layer %s", id)
		return 0, 0
	}
	for _, id := range []string{"glyphs=3", "mouse=1", "login", "check"} {
		x, y := at(id)
		m = click(m, x, y)
	}
	f := m.first
	if !slices.Equal(f.choice[:2], []int{1, 3}) || !f.boxes[2].Checked || f.boxes[0].Checked || f.focus != frCheck {
		t.Fatalf("after the clicks: choices %v, boxes %v, focus %d", f.choice, f.boxes, f.focus)
	}
}

func TestFirstRunGolden(t *testing.T) {
	set := func(o *Options) {
		o.Settings.UI.FirstRun = true
		o.Settings.Video.YtdlpPath = "/nonexistent/yt-dlp" // the same on every machine
		o.StartAtLogin = func(context.Context) error { return nil }
	}
	for _, tc := range []goldenCase{
		{name: "firstrun_120x32_ansi", w: 120, h: 32, d: sampleDaemon(), set: set, wait: labelCheckUpdates},
		{name: "firstrun_80x24_ansi", w: 80, h: 24, d: sampleDaemon(), set: set, wait: labelCheckUpdates},
		{name: "firstrun_browsers_80x24_ansi", w: 80, h: 24, d: sampleDaemon(), wait: labelCheckUpdates, set: func(o *Options) {
			set(o)
			o.Browsers = sampleBrowsers()
		}},
	} {
		tc.profile = colorprofile.ANSI
		t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
	}
}
