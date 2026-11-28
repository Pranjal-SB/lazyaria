package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// The wheel does not move an edit to another row, so enter saves the
// text to the setting it was typed for.
func TestSettingsWheelKeepsEdit(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.open_command")
	u.Send(key("enter"))
	u.Send(tea.MouseWheelMsg{X: 10, Y: 10, Button: tea.MouseWheelDown})
	u.Send(tea.MouseWheelMsg{X: 10, Y: 10, Button: tea.MouseWheelDown})
	u.Send(key("X"))
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set ui.open_command xdg-openX")
	u.quit(t)
}

// A proxy's password never shows; typing in the field shows the value.
func TestSettingsMasksCredentials(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	d.config = []ipc.ConfigEntry{{Key: "network.all_proxy", Value: "http://user:secret@proxy:3128", Source: "override", Live: true}}
	u := openSettings(t, d, 120, 32, "network.all_proxy")
	u.waitFor(t, "http://***@proxy:3128")
	if strings.Contains(u.screen(), "secret") {
		t.Fatalf("the password shows:\n%s", u.screen())
	}
	u.Send(key("enter"))
	u.waitFor(t, "user:secret@proxy")
	u.quit(t)
}

// A second press before the new list comes steps on from the first one.
func TestSettingsDoubleToggle(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.paste_detection")
	u.Send(key("space"))
	u.Send(key("space"))
	waitCalls(t, d, "config list", "config set ui.paste_detection false", "config set ui.paste_detection true")
	u.quit(t)
}

// A refused toggle puts the row back.
func TestSettingsRefusedToggleReverts(t *testing.T) {
	m := sampleModel(t, 120, 32)
	m.set = settingsScreen{open: true, entries: []ipc.ConfigEntry{{Key: "ui.paste_detection", Value: true}}}
	m.set, _ = m.set.change(nil, 1)
	if m.set.entries[0].Value != false {
		t.Fatalf("value %v after a toggle", m.set.entries[0].Value)
	}
	m = update(m, settingDoneMsg{key: "ui.paste_detection", prev: true, err: notConnected{}})
	if m.set.entries[0].Value != true {
		t.Fatalf("value %v after a refusal", m.set.entries[0].Value)
	}
}

// Replies that come out of order do not undo newer ones.
func TestSettingsDropsOldReplies(t *testing.T) {
	m := sampleModel(t, 120, 32)
	m.set = settingsScreen{open: true}
	newer := []ipc.ConfigEntry{{Key: "ui.units", Value: "si", Source: "override"}}
	older := []ipc.ConfigEntry{{Key: "ui.units", Value: "iec", Source: "default"}}
	m.listSeq = 2
	m = update(m, configListMsg{seq: 2, es: newer}, configListMsg{seq: 1, es: older})
	if v := m.set.entries[0].Value; v != "si" {
		t.Fatalf("an older list replaced a newer one: %v", v)
	}
	s1, s2 := *m.o.Settings, *m.o.Settings
	s1.UI.Glyphs, s2.UI.Glyphs = "nerd", "ascii"
	m.reloadSeq = 2
	m = update(m, settingsMsg{seq: 2, s: &s2}, settingsMsg{seq: 1, s: &s1})
	if g := m.o.Settings.UI.Glyphs; g != "ascii" {
		t.Fatalf("an older reload replaced a newer one: %s", g)
	}
}

// Enter on text that did not change saves nothing, so no override is pinned.
func TestSettingsUnchangedEditSavesNothing(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.open_command")
	u.Send(key("enter"))
	u.Send(key("enter"))
	u.Send(key("j"))
	u.waitFor(t, settingsLine("ui.open_folder_command"))
	if m := u.quit(t); m.set.editing || len(d.called()) != 1 {
		t.Fatalf("editing %v, calls %q", m.set.editing, d.called())
	}
}

func TestSettingsNotUsedYetMark(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.sort")
	for _, l := range strings.Split(u.quit(t).View().Content, "\n") {
		if strings.Contains(l, settingsLine("ui.sort")) && !strings.Contains(l, textNotUsedYet) {
			t.Fatalf("ui.sort is not marked: %q", l)
		}
		if strings.Contains(l, " units ") && strings.Contains(l, textNotUsedYet) {
			t.Fatalf("ui.units is marked: %q", l)
		}
	}
}

// A paste goes to the screen in front, as keys do.
func TestPasteGoesToFrontScreen(t *testing.T) {
	m := update(New(firstRunOptions(t)), tea.WindowSizeMsg{Width: 120, Height: 32},
		connectedMsg{d: newFakeDaemon()}, firstRunListMsg{})
	m.add = newAddForm(m.theme, "/dl", nil)
	m.first.setFocus(frDir)
	m = update(m, tea.PasteMsg{Content: "/x"})
	if !strings.HasSuffix(m.first.dir.Value(), "/x") || m.add.fields[stopLink].Value() != "" {
		t.Fatalf("first-run folder %q, add link %q", m.first.dir.Value(), m.add.fields[stopLink].Value())
	}
	m.first = firstRun{}
	m.set = settingsScreen{open: true, entries: []ipc.ConfigEntry{{Key: "ui.open_command", Value: "o"}}}
	m.set, _ = m.set.change(nil, 1)
	m = update(m, tea.PasteMsg{Content: "pen"})
	if m.set.edit.Value() != "open" || m.add.fields[stopLink].Value() != "" {
		t.Fatalf("settings field %q, add link %q", m.set.edit.Value(), m.add.fields[stopLink].Value())
	}
}

// ~/ in a folder means the home folder, which the daemon cannot know.
func TestSettingsExpandsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "downloads.dir")
	u.Send(key("enter"))
	u.Send(tea.PasteMsg{Content: "~/dl"})
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set downloads.dir "+filepath.Join(home, "dl"))
	u.quit(t)
}
