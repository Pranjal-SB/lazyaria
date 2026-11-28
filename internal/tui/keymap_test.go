package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// The config accepts a binding for exactly the actions the table has.
func TestKeyActionsMatchTable(t *testing.T) {
	var actions []string
	for _, d := range keyTable {
		actions = append(actions, d.action)
	}
	if !slices.Equal(actions, config.KeyActions) {
		t.Fatalf("key table %q\nconfig.KeyActions %q", actions, config.KeyActions)
	}
}

func bound(s *config.Settings, kv ...string) *config.Settings {
	c := *s
	c.Keys = map[string][]string{}
	for i := 0; i < len(kv); i += 2 {
		c.Keys[kv[i]] = strings.Split(kv[i+1], ",")
	}
	return &c
}

func keysOf(table []keyDef, action string) []string {
	for _, d := range table {
		if d.action == action {
			return d.keys
		}
	}
	return nil
}

func TestKeymapOverrideReplaces(t *testing.T) {
	table, problems := keymap(bound(options(t).Settings, "quit", "Q", "pause_resume", "p,space"))
	if !slices.Equal(keysOf(table, actQuit), []string{"Q"}) || !slices.Equal(keysOf(table, actToggle), []string{"p", "space"}) {
		t.Fatalf("quit %q, pause %q", keysOf(table, actQuit), keysOf(table, actToggle))
	}
	if !slices.Equal(keysOf(table, actDown), []string{"j", "down"}) || len(problems) != 0 {
		t.Fatalf("down %q, problems %q", keysOf(table, actDown), problems)
	}
	if !slices.Equal(keysOf(keyTable, actQuit), []string{"q", "ctrl+c"}) {
		t.Fatal("keymap changed the default table")
	}
}

func TestKeymapConflictReported(t *testing.T) {
	// x is remove's by default; down comes before quit in KeyActions
	table, problems := keymap(bound(options(t).Settings, "quit", "x,J", "down", "J", "help", "esc,?"))
	if !slices.Equal(keysOf(table, actDown), []string{"J"}) || !slices.Equal(keysOf(table, actQuit), []string{"x"}) {
		t.Fatalf("down %q, quit %q", keysOf(table, actDown), keysOf(table, actQuit))
	}
	if !slices.Equal(keysOf(table, actRemove), []string{"delete"}) || len(keysOf(table, actDetDown)) != 0 {
		t.Fatalf("remove %q, details_down %q", keysOf(table, actRemove), keysOf(table, actDetDown))
	}
	if !slices.Equal(keysOf(table, actHelp), []string{"?"}) {
		t.Fatalf("help %q, want esc refused", keysOf(table, actHelp))
	}
	// taking x from remove is what a binding does, so it is no problem
	want := []string{`"J" is bound to both down and quit; down keeps it`, `keys.help: "esc"`}
	for _, w := range want {
		if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, w) }) {
			t.Errorf("no problem saying %q in %q", w, problems)
		}
	}
	if len(problems) != len(want) {
		t.Errorf("problems %q", problems)
	}
}

func TestCtrlCAlwaysQuits(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := options(t, d)
	o.Settings = bound(o.Settings, "quit", "Q", "help", "ctrl+c")
	u := startTUI(t, o, 100, 30)
	u.waitFor(t, "a.iso")
	u.Send(key("q")) // no longer quit
	u.Send(key(","))
	u.waitFor(t, titleSettings)
	u.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	u.FinalModel(t, teatest.WithFinalTimeout(5*time.Second))
}

func TestHelpShowsRebound(t *testing.T) {
	o := options(t)
	o.Settings = bound(o.Settings, "quit", "Q")
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 40}, key("?"))
	v := m.helpView(118, 38).body
	if !strings.Contains(v, "Q") || strings.Contains(v, "q ctrl+c") {
		t.Fatalf("help does not show the binding:\n%s", v)
	}
	if hintKey(m, actQuit) != "Q" {
		t.Fatalf("footer shows %q for quit", hintKey(m, actQuit))
	}
}

func hintKey(m Model, action string) string {
	for _, h := range m.hints() {
		if h.action == action {
			return h.key
		}
	}
	return ""
}

func TestRebindLiveReload(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := options(t, d)
	reloadTo(&o, func(s *config.Settings) { s.Keys = map[string][]string{"add": {"n"}, "quit": {"x"}, "help": {"esc"}} })
	u := startTUI(t, o, 100, 30)
	u.waitFor(t, "a.iso")
	configChanged(d)
	u.waitFor(t, `keys.help: "esc"`) // the toast after the reload
	u.Send(key("n"))
	u.waitFor(t, titleAdd)
	u.Send(key("esc"))
	u.Send(key("x"))
	u.FinalModel(t, teatest.WithFinalTimeout(5*time.Second))
}
