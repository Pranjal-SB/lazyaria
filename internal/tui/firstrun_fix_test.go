package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func shiftTab() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift} }

// A login service that cannot be set up says why once the screen closes;
// the other choices are saved by then.
func TestFirstRunLoginErrorToast(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := firstRunOptions(t, d)
	o.StartAtLogin = func(context.Context) error { return errors.New("systemctl --user enable lazyaria: exit status 1") }
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, labelCheckUpdates)
	for range 3 {
		u.Send(shiftTab()) // glyphs, mouse, start with login
	}
	u.Send(key("space"))
	u.Send(key("enter"))
	u.waitFor(t, "systemctl --user enable lazyaria: exit status 1")
	waitCalls(t, d, "config list", "config set ui.first_run false")
	if m := u.quit(t); m.first.open {
		t.Fatal("the screen stayed open")
	}
}

func TestFirstRunExpandsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	m := update(New(firstRunOptions(t)), tea.WindowSizeMsg{Width: 120, Height: 32},
		connectedMsg{d: newFakeDaemon()}, firstRunListMsg{})
	m.first.dir.SetValue("~/dl")
	if got := m.first.values().dir; got != filepath.Join(home, "dl") {
		t.Fatalf("folder %q", got)
	}
	if got := expandHome("~"); got != home {
		t.Fatalf("~ is %q", got)
	}
	for _, p := range []string{"/abs", "rel", "~user/x", ""} {
		if got := expandHome(p); got != p {
			t.Errorf("expandHome(%q) = %q", p, got)
		}
	}
}

// The key problems toast once; a reload that leaves them as they were
// does not show them again over another note.
func TestKeyToastOnlyWhenChanged(t *testing.T) {
	o := options(t)
	o.Settings = bound(o.Settings, "help", "esc,?")
	m := New(o)
	if m.keysToast() == nil {
		t.Fatal("no toast for a problem at start")
	}
	same := *o.Settings
	if _, cmd := m.applySettings(settingsMsg{s: &same}); cmd != nil {
		t.Fatal("a reload with the same problems toasts again")
	}
	other := *bound(o.Settings, "help", "ctrl+c,?")
	if _, cmd := m.applySettings(settingsMsg{s: &other}); cmd == nil {
		t.Fatal("a reload with new problems does not toast")
	}
	fixed := *bound(o.Settings)
	if m, _ = m.applySettings(settingsMsg{s: &fixed}); len(m.keyProblems) != 0 {
		t.Fatalf("problems %q after the fix", m.keyProblems)
	}
}
