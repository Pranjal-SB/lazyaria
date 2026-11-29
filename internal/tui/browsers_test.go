package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// fakeBrowsers records what the TUI asks of the browser setup, and
// changes its states the way the real one would.
type fakeBrowsers struct {
	mu    sync.Mutex
	rows  []browser.Status
	calls []string
	err   error

	statuses int // how many times Status was asked

	onInstall func() // called when Install starts; tests note the order
}

func (f *fakeBrowsers) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeBrowsers) statusCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statuses
}

func (f *fakeBrowsers) Status() []browser.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses++
	return slices.Clone(f.rows)
}

func (f *fakeBrowsers) set(id string, st browser.State) {
	for i := range f.rows {
		if f.rows[i].ID == id {
			f.rows[i].State = st
			f.rows[i].Offer = st == browser.NotConnected || st == browser.Broken
		}
	}
}

// only is the states of the named browsers, as the real Install and Uninstall answer.
func (f *fakeBrowsers) only(ids []string) []browser.Status {
	return slices.DeleteFunc(slices.Clone(f.rows), func(r browser.Status) bool { return !slices.Contains(ids, r.ID) })
}

func (f *fakeBrowsers) Install(_ context.Context, ids ...string) ([]browser.Status, error) {
	if f.onInstall != nil {
		f.onInstall()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "install "+strings.Join(ids, ","))
	if f.err != nil {
		return nil, f.err
	}
	for _, id := range ids {
		f.set(id, browser.Restart)
	}
	return f.only(ids), nil
}

func (f *fakeBrowsers) Uninstall(ids ...string) ([]browser.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "uninstall "+strings.Join(ids, ","))
	for _, id := range ids {
		f.set(id, browser.NotConnected)
	}
	return f.only(ids), nil
}

func sampleBrowsers() *fakeBrowsers {
	return &fakeBrowsers{rows: []browser.Status{
		{ID: "chromium", Name: "Chromium", State: browser.NotConnected, Offer: true, Tested: true, Detail: "not connected", Fix: "run `laria browser install`"},
		{ID: "helium", Name: "Helium", State: browser.Connected, Tested: true, Detail: "connected"},
		{ID: "firefox", Name: "Firefox", State: browser.AddonPending, Tested: true, Detail: "the Firefox add-on is not published yet"},
		{ID: "brave", Name: "Brave", State: browser.Unsupported, Detail: "native messaging is blocked for Flatpak and Snap browsers; install the browser from your distribution's packages (untested)"},
	}}
}

// browsersModel is the settings screen at w by h, on the Browsers tab.
func browsersModel(t *testing.T, b *fakeBrowsers, w, h int) Model {
	t.Helper()
	o := options(t)
	o.Browsers = b
	m := update(New(o), tea.WindowSizeMsg{Width: w, Height: h}, connectedMsg{d: settingsDaemon(t)})
	m, cmd := m.run(actSettings)
	_ = cmd
	m = update(m, configListMsg{seq: m.listSeq, es: schemaEntries(t), show: true}, brStatusMsg{b.Status()})
	for range len(m.set.sections()) - 1 {
		m = update(m, key("]"))
	}
	if !m.set.br.on {
		t.Fatalf("the Browsers tab did not open; tabs %v", m.set.sections())
	}
	return m
}

func TestBrowsersTabHiddenWhenNil(t *testing.T) {
	m := settingsModel(t, 120, 32)
	if slices.Contains(m.set.sections(), tabBrowsers) {
		t.Fatalf("tabs %v with no browser setup", m.set.sections())
	}
	for range len(m.set.sections()) + 1 {
		m = update(m, key("]"))
		if m.set.br.on {
			t.Fatal("a tab key reached the Browsers tab")
		}
	}
}

func TestBrowsersTabRows(t *testing.T) {
	m := browsersModel(t, sampleBrowsers(), 120, 32)
	if got := m.set.sections(); got[len(got)-1] != tabBrowsers {
		t.Fatalf("tabs %v, want browsers last", got)
	}
	v := ansi.Strip(m.View().Content)
	for _, want := range []string{"Chromium  not connected", "Helium    connected", "Firefox   add-on not published yet",
		"Brave     not supported (Flatpak/Snap) (untested)"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q in:\n%s", want, v)
		}
	}
}

func TestBrowsersTabInstall(t *testing.T) {
	b := sampleBrowsers()
	m := browsersModel(t, b, 120, 32)
	m, cmd := m.browsersInput(key("enter").(tea.KeyPressMsg), "")
	if !m.brBusy {
		t.Fatal("not busy while it installs")
	}
	m = update(m, cmd())
	if got := b.called(); !slices.Equal(got, []string{"install chromium"}) {
		t.Fatalf("calls %q", got)
	}
	if m.brBusy || m.set.br.rows[0].State != browser.Restart || m.toast.text != "Restart Chromium to finish" {
		t.Fatalf("after: busy %v, state %v, toast %q", m.brBusy, m.set.br.rows[0].State, m.toast.text)
	}
}

func TestBrowsersTabInstallError(t *testing.T) {
	b := sampleBrowsers()
	b.err = errors.New("this is a development build, which has no signed extension")
	m := browsersModel(t, b, 120, 32)
	m, cmd := m.browsersInput(key("enter").(tea.KeyPressMsg), "")
	m = update(m, cmd())
	if !m.toast.bad || !strings.Contains(m.toast.text, "development build") {
		t.Fatalf("toast %+v", m.toast)
	}
}

func TestBrowsersTabUninstall(t *testing.T) {
	b := sampleBrowsers()
	m := browsersModel(t, b, 120, 32)
	m = update(m, key("j"))
	m, cmd := m.browsersInput(key("space").(tea.KeyPressMsg), "")
	m = update(m, cmd())
	if got := b.called(); !slices.Equal(got, []string{"uninstall helium"}) {
		t.Fatalf("calls %q", got)
	}
	if m.set.br.rows[1].State != browser.NotConnected {
		t.Fatalf("rows %+v", m.set.br.rows)
	}
}

// A state that cannot be changed from here does nothing; its fix says why.
func TestBrowsersTabOtherStatesDoNothing(t *testing.T) {
	b := sampleBrowsers()
	m := browsersModel(t, b, 120, 32)
	m = update(m, key("G"))
	if _, cmd := m.browsersInput(key("enter").(tea.KeyPressMsg), ""); cmd != nil {
		t.Fatal("enter on an unsupported browser did something")
	}
	if got := b.called(); len(got) != 0 {
		t.Fatalf("calls %q", got)
	}
}

func TestBrowsersTabFixShown(t *testing.T) {
	m := browsersModel(t, sampleBrowsers(), 120, 32)
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "run `laria browser install`") {
		t.Fatalf("no fix under the selected row:\n%s", v)
	}
	m = update(m, key("G"))
	v := ansi.Strip(m.View().Content)
	if !strings.Contains(v, "native messaging is blocked") || strings.Contains(v, "run `laria browser install`") {
		t.Fatalf("the detail of the selected row only should show:\n%s", v)
	}
}

// A click selects a row; a click on the selected row does what enter does.
func TestBrowsersTabClick(t *testing.T) {
	b := sampleBrowsers()
	m := browsersModel(t, b, 120, 32)
	m, cmd := m.settingsClick("br", "helium")
	if cmd != nil || m.set.br.sel != 1 || len(b.called()) != 0 {
		t.Fatalf("a first click changed something: sel %d, calls %q", m.set.br.sel, b.called())
	}
	m, _ = m.settingsClick("br", "chromium")
	m, cmd = m.settingsClick("br", "chromium")
	if cmd == nil {
		t.Fatal("a click on a not connected row did nothing")
	}
	update(m, cmd())
	if got := b.called(); !slices.Equal(got, []string{"install chromium"}) {
		t.Fatalf("calls %q", got)
	}
}

func TestBrowsersGolden(t *testing.T) {
	set := func(o *Options) { o.Browsers = sampleBrowsers() }
	next := func(n int) []tea.Msg {
		ks := []tea.Msg{key(",")}
		for range n {
			ks = append(ks, key("]"))
		}
		return ks
	}
	secs := len(settingsModel(t, 120, 32).set.sections())
	for _, tc := range []goldenCase{
		{name: "browsers_80x24_ansi", w: 80, h: 24, d: settingsDaemon(t), set: set, keys: next(secs), settle: "remember_last_dir", wait: "Helium"},
		{name: "browsers_40x12_ansi", w: 40, h: 12, d: settingsDaemon(t), set: set, keys: next(secs), settle: "remember_last_dir", wait: "Helium"},
	} {
		tc.profile = colorprofile.ANSI
		t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
	}
}

// Our files are there in every state but Unsupported, so enter can remove them.
func TestBrowsersTabUninstallsHalfConnected(t *testing.T) {
	for _, st := range []browser.State{browser.AddonPending, browser.Disabled, browser.Removed} {
		b := sampleBrowsers()
		b.set("firefox", st)
		m := browsersModel(t, b, 120, 32)
		m = update(m, key("j"), key("j"))
		m, cmd := m.browsersInput(key("enter").(tea.KeyPressMsg), "")
		if cmd == nil {
			t.Fatalf("%s: enter does nothing", st)
		}
		update(m, cmd())
		if got := b.called(); !slices.Equal(got, []string{"uninstall firefox"}) {
			t.Fatalf("%s: calls %q", st, got)
		}
	}
}

// Closing the screen does not stop the connect, so it must not free a second one to race it.
func TestBrowsersTabBusyOutlivesEsc(t *testing.T) {
	b := sampleBrowsers()
	m := browsersModel(t, b, 120, 32)
	m, first := m.browsersInput(key("enter").(tea.KeyPressMsg), "")
	m, _ = m.browsersInput(key("esc").(tea.KeyPressMsg), "")
	m = update(m, brStatusMsg{b.Status()})
	m, _ = m.toggleBrowser()
	if !m.brBusy {
		t.Fatal("esc freed the busy flag")
	}
	m.set = settingsScreen{open: true, br: browsersTab{offered: true, on: true, rows: b.Status()}}
	if _, again := m.toggleBrowser(); again != nil {
		t.Fatal("a second action started while the first runs")
	}
	if m = update(m, first()); m.brBusy {
		t.Fatal("still busy after it finished")
	}
}
