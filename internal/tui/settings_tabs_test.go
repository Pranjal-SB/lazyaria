package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

// settingsModel is the sample list at w by h with the settings screen
// open on every setting.
func settingsModel(t *testing.T, w, h int) Model {
	t.Helper()
	m, _ := sampleModel(t, w, h).run(actSettings)
	m = update(m, configListMsg{seq: m.listSeq, es: schemaEntries(t), show: true})
	if !m.set.open || len(m.set.entries) == 0 {
		t.Fatal("the settings screen did not open with its list")
	}
	return m
}

func section(m Model) string { return settingSection(m.set.cur().Key) }

// The screen has a tab per section in the daemon's order, and the tab
// keys of the main screen move between them, round at the ends.
func TestSettingsTabsKeys(t *testing.T) {
	m := settingsModel(t, 120, 32)
	secs := m.set.sections()
	if len(secs) < 3 || secs[0] != "downloads" || slices.Contains(secs, "keys") || slices.Contains(secs, "theme") {
		t.Fatalf("sections %v", secs)
	}
	if section(m) != secs[0] {
		t.Fatalf("opens on %s", section(m))
	}
	m = update(m, key("]"))
	if section(m) != secs[1] || m.set.sel != slices.IndexFunc(m.set.entries, func(e ipc.ConfigEntry) bool { return settingSection(e.Key) == secs[1] }) {
		t.Fatalf("] went to %s", m.set.cur().Key)
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, key("["))
	if section(m) != secs[len(secs)-1] {
		t.Fatalf("[ from the first tab went to %s, want the last", section(m))
	}
	m = update(m, key("tab"))
	if section(m) != secs[0] {
		t.Fatalf("tab from the last tab went to %s, want the first", section(m))
	}
}

// Moving stays in the section, and only its settings are drawn.
func TestSettingsMoveStaysInTab(t *testing.T) {
	m := settingsModel(t, 120, 32)
	m = update(m, key("]"))
	sec := section(m)
	m = update(m, key("G"))
	last := m.set.cur().Key
	m = update(m, key("j"))
	if section(m) != sec || m.set.cur().Key != last {
		t.Fatalf("j past the end of %s went to %s", sec, m.set.cur().Key)
	}
	m = update(m, key("g"), key("k"))
	if section(m) != sec {
		t.Fatalf("k past the start of %s went to %s", sec, m.set.cur().Key)
	}
	lines, _, _ := m.set.settingsLines(118, "lazyaria")
	for _, l := range lines {
		if k := m.set.entries[l.entry].Key; settingSection(k) != sec {
			t.Fatalf("%s is drawn on the %s tab", k, sec)
		}
	}
}

// A rebound next_tab key moves between sections too; the screen's own
// keys stay its own.
func TestSettingsTabsRebound(t *testing.T) {
	o := options(t)
	o.Settings = bound(o.Settings, "next_tab", "N", "prev_tab", "space")
	var tm tea.Model = New(o)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	d := sampleDaemon()
	tm, _ = tm.Update(connectedMsg{d: d, snap: d.snap})
	m, _ := tm.(Model).run(actSettings)
	m = update(m, configListMsg{seq: m.listSeq, es: schemaEntries(t), show: true})
	secs := m.set.sections()
	if m = update(m, key("N")); section(m) != secs[1] {
		t.Fatalf("N went to %s", section(m))
	}
	if m = update(m, key("space")); section(m) != secs[1] {
		t.Fatalf("space, the screen's own key, went to %s", section(m))
	}
	keys := ansi.Strip(strings.Split(m.View().Content, "\n")[30])
	if !strings.HasPrefix(strings.TrimSpace(keys), "N switch section") { // not space, which the screen keeps for itself
		t.Fatalf("keys line %q does not name the bound keys", keys)
	}
}

// Each drawn tab is clickable where it is drawn and shows its section;
// a click on a tab ends an edit. On a narrow screen the selected tab
// is always drawn.
func TestSettingsTabsClick(t *testing.T) {
	for _, w := range []int{120, 80, 40} {
		m := settingsModel(t, w, 24)
		secs := m.set.sections()
		for i := range secs {
			m.set.showTab(i)
			line := ansi.Strip(strings.Split(m.View().Content, "\n")[0])
			_, _, spans := m.settingsTabs(w)
			if spans[i][1] == 0 {
				t.Fatalf("%d wide: the selected tab %s is not drawn: %q", w, secs[i], line)
			}
			for j, sp := range spans {
				if sp[1] == 0 {
					continue
				}
				if got := ansi.Cut(line, sp[0], sp[0]+sp[1]); got != sectionLabel(secs[j]) || sp[0]+sp[1] > w {
					t.Fatalf("%d wide: %q drawn where tab %s is", w, got, secs[j])
				}
			}
		}
		m.set.showTab(0)
		m.set, _ = m.set.change(nil, 1) // downloads.dir is typed in
		if !m.set.editing {
			t.Fatal("enter on downloads.dir did not start an edit")
		}
		_, _, spans := m.settingsTabs(w)
		j := slices.IndexFunc(spans[1:], func(sp [2]int) bool { return sp[1] > 0 }) + 1
		if j == 0 {
			continue
		}
		m = click(m, spans[j][0], 0)
		if m.set.editing || section(m) != secs[j] {
			t.Fatalf("%d wide: a click on tab %s gave %s, editing %v", w, secs[j], section(m), m.set.editing)
		}
		m = click(m, 5, settingsTop+1) // the first row, under the tabs and the box's top
		if m.set.sel != slices.IndexFunc(m.set.entries, func(e ipc.ConfigEntry) bool { return settingSection(e.Key) == secs[j] }) {
			t.Fatalf("%d wide: a click on the first row selected %s", w, m.set.cur().Key)
		}
	}
}

// The key line only names tab keys the screen passes on: a key it uses
// itself would be shown but never switch the tab.
func TestSettingsTabHintSkipsKeysTheScreenUses(t *testing.T) {
	m := settingsModel(t, 120, 32)
	m.keys, _ = keymap(bound(m.o.Settings, "next_tab", "right", "prev_tab", "["))
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "[ switch section") || strings.Contains(v, "right") {
		t.Fatalf("the key line names a dead key:\n%s", v)
	}
	m.keys, _ = keymap(bound(m.o.Settings, "next_tab", "right", "prev_tab", "g"))
	if v := ansi.Strip(m.View().Content); strings.Contains(v, " section") {
		t.Fatalf("the key line has a tab hint with no live key:\n%s", v)
	}
}

// A click on a tab ends the edit and drops the error of the refused value.
func TestSettingsTabClickClearsError(t *testing.T) {
	m := settingsModel(t, 120, 24)
	m.set, _ = m.set.change(nil, 1)
	m.set.err, m.set.errKey = "refused", m.set.cur().Key
	_, _, spans := m.settingsTabs(120)
	m = click(m, spans[1][0], 0)
	if m.set.editing || m.set.err != "" || m.set.errKey != "" {
		t.Fatalf("editing %v, error %q for %q after a click on a tab", m.set.editing, m.set.err, m.set.errKey)
	}
}
