package tui

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/desktop"
)

// fakeDesktop records what the TUI asks of the desktop setup and moves
// its states the way the real one would.
type fakeDesktop struct {
	mu        sync.Mutex
	rows      []desktop.Status
	calls     []string
	err       error
	session   bool
	statuses  int
	onInstall func()
}

func (f *fakeDesktop) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeDesktop) statusCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statuses
}

func (f *fakeDesktop) Status() []desktop.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses++
	return slices.Clone(f.rows)
}

func (f *fakeDesktop) Session() bool { return f.session }

func (f *fakeDesktop) move(to func(desktop.Part) desktop.State, verb string, ps []desktop.Part) {
	for _, p := range ps {
		f.calls = append(f.calls, verb+" "+string(p))
		for i := range f.rows {
			if f.rows[i].Part == p && f.err == nil {
				f.rows[i].State = to(p)
			}
		}
	}
}

func (f *fakeDesktop) Install(ps ...desktop.Part) ([]desktop.Status, error) {
	if f.onInstall != nil {
		f.onInstall()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.move(func(p desktop.Part) desktop.State {
		if p == desktop.Links {
			return desktop.Default
		}
		return desktop.Installed
	}, "install", ps)
	return slices.Clone(f.rows), f.err
}

func (f *fakeDesktop) Uninstall(ps ...desktop.Part) ([]desktop.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.move(func(desktop.Part) desktop.State { return desktop.NotInstalled }, "uninstall", ps)
	return slices.Clone(f.rows), f.err
}

func sampleDesktop() *fakeDesktop {
	return &fakeDesktop{session: true, rows: []desktop.Status{
		{Part: desktop.App, Name: "app entry", State: desktop.NotInstalled},
		{Part: desktop.Links, Name: "magnet and .torrent links", State: desktop.NotInstalled},
	}}
}

// desktopModel is the settings screen at w by h, on the Desktop tab.
func desktopModel(t *testing.T, f *fakeDesktop, w, h int) Model {
	t.Helper()
	o := options(t)
	o.Desktop = f
	m := update(New(o), tea.WindowSizeMsg{Width: w, Height: h}, connectedMsg{d: settingsDaemon(t)})
	m, _ = m.run(actSettings)
	m = update(m, configListMsg{seq: m.listSeq, es: schemaEntries(t), show: true}, deskStatusMsg{f.Status()})
	for range len(m.set.sections()) - 1 {
		m = update(m, key("]"))
	}
	if !m.set.desk.on {
		t.Fatalf("the Desktop tab did not open; tabs %v", m.set.sections())
	}
	return m
}

func TestDesktopTabHiddenWhenNil(t *testing.T) {
	m := settingsModel(t, 120, 32)
	if slices.Contains(m.set.sections(), tabDesktop) {
		t.Fatalf("tabs %v with no desktop setup", m.set.sections())
	}
	for range len(m.set.sections()) + 1 {
		if m = update(m, key("]")); m.set.desk.on {
			t.Fatal("a tab key reached the Desktop tab")
		}
	}
}

func TestDesktopTabAfterBrowsers(t *testing.T) {
	o := options(t)
	o.Desktop, o.Browsers = sampleDesktop(), sampleBrowsers()
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: settingsDaemon(t)})
	m, _ = m.run(actSettings)
	m = update(m, configListMsg{seq: m.listSeq, es: schemaEntries(t), show: true})
	if s := m.set.sections(); !slices.Equal(s[len(s)-2:], []string{tabBrowsers, tabDesktop}) {
		t.Fatalf("tabs %v", s)
	}
	for range len(m.set.sections()) - 2 {
		m = update(m, key("]"))
	}
	if !m.set.br.on || m.set.desk.on {
		t.Fatalf("browsers %v desktop %v", m.set.br.on, m.set.desk.on)
	}
	if m = update(m, key("]")); !m.set.desk.on || m.set.br.on {
		t.Fatal("] from browsers did not reach desktop")
	}
}

func TestDesktopTab(t *testing.T) {
	f := sampleDesktop()
	m := desktopModel(t, f, 120, 32)
	if got := m.set.sections(); got[len(got)-1] != tabDesktop {
		t.Fatalf("tabs %v, want desktop last", got)
	}
	v := ansi.Strip(m.View().Content)
	for _, w := range []string{"app entry", "magnet and .torrent links", stateDeskNotInstalled} {
		if !strings.Contains(v, w) {
			t.Fatalf("no %q:\n%s", w, v)
		}
	}
	run := func(m Model, k string) Model {
		m, cmd := m.desktopInput(key(k).(tea.KeyPressMsg), "")
		if cmd != nil {
			m = update(m, cmd())
		}
		return m
	}
	m = run(m, "enter")
	if got := f.called(); !slices.Equal(got, []string{"install app"}) || m.toast.text != textDeskAppOn {
		t.Fatalf("calls %q toast %q", got, m.toast.text)
	}
	m = run(m, "j")
	m = run(m, "enter")
	if m.toast.text != textDeskLinksOn {
		t.Fatalf("toast %q", m.toast.text)
	}
	m = run(m, "enter") // default: gives them back
	if got := f.called(); got[len(got)-1] != "uninstall links" || m.toast.text != textDeskLinksOff {
		t.Fatalf("calls %q toast %q", got, m.toast.text)
	}
	f.rows[1].State = desktop.NotDefault
	m = update(m, deskStatusMsg{f.Status()})
	m = run(m, "enter")
	if got := f.called(); got[len(got)-1] != "install links" {
		t.Fatalf("not_default: calls %q", got)
	}
	m = run(m, "k")
	m = run(m, "enter") // installed app: out of the list
	if got := f.called(); got[len(got)-1] != "uninstall app" || m.toast.text != textDeskAppOff {
		t.Fatalf("calls %q toast %q", got, m.toast.text)
	}
}

func TestDesktopTabError(t *testing.T) {
	f := sampleDesktop()
	f.err = errors.New("no xdg-mime")
	m := desktopModel(t, f, 120, 32)
	m, cmd := m.toggleDesktop()
	m = update(m, cmd())
	if m.toast.text != "no xdg-mime" || !m.toast.bad || m.deskBusy {
		t.Fatalf("toast %+v busy %v", m.toast, m.deskBusy)
	}
}

// A click selects a row; a click on the selected row does what enter does.
func TestDesktopTabClick(t *testing.T) {
	f := sampleDesktop()
	m := desktopModel(t, f, 120, 32)
	m, cmd := m.settingsClick("desk", "links")
	if cmd != nil || m.set.desk.sel != 1 || len(f.called()) != 0 {
		t.Fatalf("a first click changed something: sel %d calls %q", m.set.desk.sel, f.called())
	}
	m, cmd = m.settingsClick("desk", "links")
	if cmd == nil {
		t.Fatal("a second click did nothing")
	}
	update(m, cmd())
	if got := f.called(); !slices.Equal(got, []string{"install links"}) {
		t.Fatalf("calls %q", got)
	}
}
