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
	// taking x from remove is what a binding does, so it is no problem;
	// taking details_down's only key leaves it with none, which is
	want := []string{`"J" is bound to both down and quit; down keeps it`, `keys.help: "esc"`, "details_down has no key left"}
	for _, w := range want {
		if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, w) }) {
			t.Errorf("no problem saying %q in %q", w, problems)
		}
	}
	if len(problems) != len(want) {
		t.Errorf("problems %q", problems)
	}
}

// keyNameOK follows how Bubble Tea names real key presses.
func TestKeyNamesMatchBubbleTea(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{
		{Code: 'q', Text: "q"},
		{Code: 'q', ShiftedCode: 'Q', Mod: tea.ModShift, Text: "Q"},
		{Code: 'q', Mod: tea.ModCtrl},
		{Code: 'q', Mod: tea.ModCtrl | tea.ModShift},
		{Code: 'x', Mod: tea.ModAlt},
		{Code: ',', Text: ","},
		{Code: '+', Text: "+"},
		{Code: '+', Mod: tea.ModCtrl},
		{Code: tea.KeySpace, Text: " "},
		{Code: tea.KeyTab, Mod: tea.ModShift},
		{Code: tea.KeyEnter},
		{Code: tea.KeyF5},
		{Code: tea.KeyPgDown, Mod: tea.ModCtrl},
		{Code: tea.KeyDelete},
	} {
		if !keyNameOK(k.String()) {
			t.Errorf("%q, the name of a real key press, is refused", k.String())
		}
	}
	for _, d := range keyTable {
		for _, k := range d.keys {
			if !keyNameOK(k) {
				t.Errorf("default key %q of %s is refused", k, d.action)
			}
		}
	}
	for _, k := range []string{"shift+q", "Ctrl+q", "ctrl-q", " ", "", "ctrl+Q", "shift+ctrl+q", "ctrl+ctrl+q", "enterr", "ctrl+", "q q"} {
		if keyNameOK(k) {
			t.Errorf("%q can never be pressed, but is accepted", k)
		}
	}
}

func TestKeymapReportsDeadNames(t *testing.T) {
	s := bound(options(t).Settings, "quit", "shift+q,Ctrl+q,ctrl-q, ")
	s.Keys["undo"] = []string{}
	table, problems := keymap(s)
	if len(keysOf(table, actQuit)) != 0 {
		t.Fatalf("quit kept %q", keysOf(table, actQuit))
	}
	want := []string{`"shift+q"`, `"Ctrl+q"`, `"ctrl-q"`, `" "`, "quit has no key left", "undo has no key left"}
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

func TestFooterShowsReboundSettings(t *testing.T) {
	o := options(t)
	if m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 40}); hintKey(m, actSettings) != "," {
		t.Fatalf("footer shows %q for settings, want ,", hintKey(m, actSettings))
	}
	o.Settings = bound(o.Settings, "settings", "f2")
	if m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 40}); hintKey(m, actSettings) != "f2" {
		t.Fatalf("footer shows %q for settings, want f2", hintKey(m, actSettings))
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
