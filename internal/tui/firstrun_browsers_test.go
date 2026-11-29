package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func browserFirstRunOptions(t *testing.T, b *fakeBrowsers, d *fakeDaemon) Options {
	o := firstRunOptions(t, d)
	o.Browsers = b
	return o
}

func TestFirstRunBrowsersOffered(t *testing.T) {
	b := sampleBrowsers()
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	u := startTUI(t, browserFirstRunOptions(t, b, d), 120, 32)
	u.waitFor(t, "Connect browsers (Chromium)")
	m := u.quit(t)
	if !m.first.offered(frBrowsers) || !m.first.boxes[3].Checked {
		t.Fatalf("the step is not offered and checked: %+v", m.first.toConnect)
	}
}

func TestFirstRunBrowsersNotOfferedWhenConnected(t *testing.T) {
	b := &fakeBrowsers{rows: []browser.Status{{ID: "helium", Name: "Helium", State: browser.Connected}, {ID: "brave", Name: "Brave", State: browser.Unsupported}}}
	for name, bs := range map[string]BrowserSetup{"connected": b, "none": nil} {
		o := firstRunOptions(t)
		o.Browsers = bs
		m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: newFakeDaemon()}, firstRunListMsg{})
		if !m.first.open || m.first.offered(frBrowsers) || strings.Contains(m.View().Content, "Connect browsers") {
			t.Fatalf("%s: the browser step is offered", name)
		}
		for range frStops {
			if m.first.move(1); m.first.focus == frBrowsers {
				t.Fatalf("%s: tab reached the hidden step", name)
			}
		}
	}
}

func TestFirstRunBrowsersInstalls(t *testing.T) {
	b := sampleBrowsers()
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	u := startTUI(t, browserFirstRunOptions(t, b, d), 120, 32)
	u.waitFor(t, "Connect browsers")
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set ui.first_run false")
	u.waitFor(t, "Restart Chromium to finish")
	u.quit(t)
	if got := b.called(); !slices.Equal(got, []string{"install chromium"}) {
		t.Fatalf("calls %q", got)
	}
}

// The settings are saved first and start with login last: it restarts the daemon.
func TestFirstRunBrowsersInstallsBeforeLogin(t *testing.T) {
	var order []string
	b := sampleBrowsers()
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	b.onInstall = func() { order = append(order, "install after "+strings.Join(d.called(), ",")) }
	o := browserFirstRunOptions(t, b, d)
	o.StartAtLogin = func(context.Context) error {
		order = append(order, "login after "+strings.Join(b.called(), ","))
		return nil
	}
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: d}, firstRunListMsg{toConnect: browsersToConnect(b)})
	m.first.boxes[2].Checked = true
	_, cmd := m.startFirstRun()
	cmd()
	want := []string{"install after config set ui.first_run false", "login after install chromium"}
	if !slices.Equal(order, want) {
		t.Fatalf("order %q, want %q", order, want)
	}
}

func TestFirstRunBrowsersUnchecked(t *testing.T) {
	b := sampleBrowsers()
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	u := startTUI(t, browserFirstRunOptions(t, b, d), 120, 32)
	u.waitFor(t, "Connect browsers")
	for range 3 { // from Start back to the browsers box
		u.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	}
	u.Send(key("space"))
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set ui.first_run false")
	u.quit(t)
	if got := b.called(); len(got) != 0 {
		t.Fatalf("calls %q with the box off", got)
	}
}

// A browser that fails does not keep the screen open: the settings are saved.
func TestFirstRunBrowsersFailureClosesScreen(t *testing.T) {
	b := sampleBrowsers()
	b.err = context.DeadlineExceeded
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	u := startTUI(t, browserFirstRunOptions(t, b, d), 120, 32)
	u.waitFor(t, "Connect browsers")
	u.Send(key("enter"))
	u.waitFor(t, "deadline exceeded")
	if m := u.quit(t); m.first.open {
		t.Fatal("the screen stayed open")
	}
}

// Firefox cannot finish a connect until its add-on is published, so it is not asked.
func TestFirstRunBrowsersLeavesOutFirefox(t *testing.T) {
	b := sampleBrowsers()
	b.rows = append(b.rows, browser.Status{ID: "firefox", Name: "Firefox", State: browser.NotConnected, Tested: true})
	m := update(New(browserFirstRunOptions(t, b, newFakeDaemon())), tea.WindowSizeMsg{Width: 120, Height: 32},
		connectedMsg{d: newFakeDaemon()}, firstRunListMsg{toConnect: browsersToConnect(b)})
	if got := browserNames(m.first.toConnect); got != "Chromium" {
		t.Fatalf("offered %q, want Chromium only", got)
	}
}

// Reading the browsers' profiles is slow, so Update leaves it to the command.
func TestFirstRunBrowsersNotReadInUpdate(t *testing.T) {
	b := sampleBrowsers()
	o := browserFirstRunOptions(t, b, newFakeDaemon())
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: newFakeDaemon()})
	m.firstShown = false // connecting already asked once, with the command dropped
	m, cmd := m.maybeFirstRun()
	if b.statusCalls() != 0 {
		t.Fatal("maybeFirstRun read the browsers")
	}
	msg := cmd().(firstRunListMsg)
	if b.statusCalls() != 1 || len(msg.toConnect) != 1 {
		t.Fatalf("command: %d reads, %d to connect", b.statusCalls(), len(msg.toConnect))
	}
	b.mu.Lock()
	b.statuses = 0
	b.mu.Unlock()
	m = update(m, msg)
	if b.statusCalls() != 0 || !m.first.open || !m.first.offered(frBrowsers) {
		t.Fatalf("Update read the browsers %d times (open %v)", b.statusCalls(), m.first.open)
	}
}
