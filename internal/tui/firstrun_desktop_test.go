package tui

import (
	"context"
	"errors"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/desktop"
)

func deskModel(t *testing.T, f *fakeDesktop, d *fakeDaemon) Model {
	o := firstRunOptions(t, d)
	o.Desktop = f
	var st []desktop.Status
	if f != nil && f.session {
		st = f.Status()
	}
	return update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: d}, firstRunListMsg{desk: st})
}

func TestFirstRunDesktopOffered(t *testing.T) {
	f, d := sampleDesktop(), newFakeDaemon()
	m := deskModel(t, f, d)
	v := m.View().Content
	if !strings.Contains(v, labelDeskApp) || !strings.Contains(v, labelDeskLinks) {
		t.Fatalf("boxes not shown:\n%s", v)
	}
	if m.first.boxes[4].Checked || m.first.boxes[5].Checked {
		t.Fatal("a desktop box starts checked")
	}
	_, cmd := m.startFirstRun()
	cmd()
	if got := f.called(); len(got) != 0 {
		t.Fatalf("calls %q with both unchecked", got)
	}
}

func TestFirstRunDesktopInstalls(t *testing.T) {
	var order []string
	f, d := sampleDesktop(), newFakeDaemon()
	f.onInstall = func() { order = append(order, "install after "+strings.Join(d.called(), ",")) }
	m := deskModel(t, f, d)
	m.o.StartAtLogin = nil
	m.first.boxes[4].Checked, m.first.boxes[5].Checked = true, true
	m.first.login, m.first.boxes[2].Checked = true, true
	m.o.StartAtLogin = func(context.Context) error {
		order = append(order, "login after "+strings.Join(f.called(), ","))
		return nil
	}
	m, cmd := m.startFirstRun()
	msg := cmd()
	if got := f.called(); !slices.Equal(got, []string{"install app", "install links"}) {
		t.Fatalf("calls %q", got)
	}
	if want := []string{"install after config set ui.first_run false", "install after config set ui.first_run false", "login after install app,install links"}; !slices.Equal(order, want) {
		t.Fatalf("order %q", order)
	}
	m, _ = m.firstRunDone(msg.(firstRunMsg))
	if want := textDeskAppOn + "; " + textDeskLinksOn + "; " + textLoginOn; m.toast.text != want {
		t.Fatalf("toast %q, want %q", m.toast.text, want)
	}
}

func TestFirstRunDesktopHidden(t *testing.T) {
	installed := sampleDesktop()
	installed.rows[0].State = desktop.Installed
	noSession := sampleDesktop()
	noSession.session = false
	for name, tc := range map[string]struct {
		f    *fakeDesktop
		hide []int
	}{
		"no session": {noSession, []int{frDeskApp, frDeskLinks}},
		"nil":        {nil, []int{frDeskApp, frDeskLinks}},
		"installed":  {installed, []int{frDeskApp}},
	} {
		m := deskModel(t, tc.f, newFakeDaemon())
		if tc.f == nil {
			m = update(New(firstRunOptions(t)), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: newFakeDaemon()}, firstRunListMsg{})
		}
		for _, s := range tc.hide {
			if m.first.offered(s) {
				t.Fatalf("%s: stop %d offered", name, s)
			}
		}
		for range frStops {
			if m.first.move(1); slices.Contains(tc.hide, m.first.focus) {
				t.Fatalf("%s: tab reached hidden stop %d", name, m.first.focus)
			}
		}
		if v := m.View().Content; slices.Contains(tc.hide, frDeskApp) && strings.Contains(v, labelDeskApp) {
			t.Fatalf("%s: app box shown", name)
		}
	}
	if m := deskModel(t, installed, newFakeDaemon()); !m.first.offered(frDeskLinks) {
		t.Fatal("links box hidden though not installed")
	}
}

func TestFirstRunDesktopNotReadInUpdate(t *testing.T) {
	f := sampleDesktop()
	o := firstRunOptions(t, newFakeDaemon())
	o.Desktop = f
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: newFakeDaemon()})
	m.firstShown = false
	m, cmd := m.maybeFirstRun()
	if f.statusCalls() != 0 {
		t.Fatal("maybeFirstRun read the desktop")
	}
	msg := cmd().(firstRunListMsg)
	if f.statusCalls() != 1 || len(msg.desk) != 2 {
		t.Fatalf("command: %d reads, %d rows", f.statusCalls(), len(msg.desk))
	}
	m = update(m, msg)
	if f.statusCalls() != 1 || !m.first.open || !m.first.offered(frDeskApp) {
		t.Fatalf("Update read the desktop (%d reads)", f.statusCalls())
	}
}

func TestFirstRunDesktopGolden(t *testing.T) {
	tc := goldenCase{name: "firstrun_desktop_80x24_ansi", w: 80, h: 24, d: sampleDaemon(), wait: labelDeskApp, profile: colorprofile.ANSI,
		set: func(o *Options) {
			o.Settings.UI.FirstRun = true
			o.Settings.Video.YtdlpPath = "/nonexistent/yt-dlp" // none found, on every machine
			o.Desktop = sampleDesktop()
		}}
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}

// A part that fails does not hide the one that worked before it.
func TestInstallDesktopKeepsEarlierSuccess(t *testing.T) {
	f := &errOnLinks{fakeDesktop: sampleDesktop()}
	text, bad := installDesktop(f, []desktop.Part{desktop.App, desktop.Links})
	if want := textDeskAppOn + "; no xdg-mime"; text != want || !bad {
		t.Fatalf("toast %q bad %v, want %q", text, bad, want)
	}
}

type errOnLinks struct{ *fakeDesktop }

func (e *errOnLinks) Install(ps ...desktop.Part) ([]desktop.Status, error) {
	if ps[0] == desktop.Links {
		return nil, errors.New("no xdg-mime")
	}
	return e.fakeDesktop.Install(ps...)
}

// The Start line, the error and the keys stay on a short screen with
// every choice offered.
func TestFirstRunDesktopFitsTightScreen(t *testing.T) {
	b := sampleBrowsers()
	f := sampleDesktop()
	o := browserFirstRunOptions(t, b, newFakeDaemon())
	o.Desktop = f
	o.StartAtLogin = func(context.Context) error { return nil }
	m := update(New(o), tea.WindowSizeMsg{Width: 80, Height: 24}, connectedMsg{d: newFakeDaemon()},
		firstRunListMsg{toConnect: browsersToConnect(b), desk: f.Status()})
	m.first.err = "config refused"
	v := ansi.Strip(m.View().Content)
	for _, w := range []string{"[ Start ]", "config refused", "enter start   tab next", labelDeskLinks, "Connect browsers"} {
		if !strings.Contains(v, w) {
			t.Fatalf("no %q:\n%s", w, v)
		}
	}
}

func TestFirstRunDesktopTightGolden(t *testing.T) {
	refused := sampleDaemon()
	refused.fail = map[string]error{"ConfigSet": errors.New("config refused")}
	for _, tc := range []goldenCase{
		{name: "firstrun_all_80x24_ansi", d: sampleDaemon(), wait: labelDeskApp},
		{name: "firstrun_all_err_80x24_ansi", d: refused, ready: "Connect browsers", keys: []tea.Msg{key("enter")}, wait: "config refused"},
	} {
		tc.w, tc.h, tc.profile = 80, 24, colorprofile.ANSI
		tc.set = func(o *Options) {
			o.Settings.UI.FirstRun = true
			o.Settings.Video.YtdlpPath = "/nonexistent/yt-dlp" // none found, on every machine
			o.StartAtLogin = func(context.Context) error { return nil }
			o.Browsers = sampleBrowsers()
			o.Desktop = sampleDesktop()
		}
		t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
	}
}
