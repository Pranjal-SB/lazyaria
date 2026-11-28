package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// settingsScreen lists the settings from the daemon and changes them
// through it. The daemon checks and saves each value, and its
// config.changed event brings the new list back.
type settingsScreen struct {
	open     bool
	entries  []ipc.ConfigEntry
	sel, top int // the selected entry; the first body line shown

	editing bool
	edit    form.Field // the value being typed
	editW   int        // the width the field was last given
	err     string     // the daemon's answer to the last change of errKey
	errKey  string
}

type (
	// configListMsg is the daemon's settings list; show opens the screen.
	configListMsg struct {
		es   []ipc.ConfigEntry
		show bool
		err  error
	}
	// settingDoneMsg is how a change of key went.
	settingDoneMsg struct {
		key string
		err error
	}
)

// shownSettings leaves out key bindings, colours and the file's format
// version, which are edited in the config file.
func shownSettings(es []ipc.ConfigEntry) []ipc.ConfigEntry {
	var out []ipc.ConfigEntry
	for _, e := range es {
		if sec, _, ok := strings.Cut(e.Key, "."); ok && sec != "keys" && sec != "theme" {
			out = append(out, e)
		}
	}
	return out
}

// withEntries takes a new list and keeps the same setting selected.
func (s settingsScreen) withEntries(es []ipc.ConfigEntry) settingsScreen {
	key := s.cur().Key
	s.entries = shownSettings(es)
	if i := slices.IndexFunc(s.entries, func(e ipc.ConfigEntry) bool { return e.Key == key }); i >= 0 {
		s.sel = i
	}
	s.sel = min(s.sel, max(len(s.entries)-1, 0))
	return s
}

func (s settingsScreen) cur() ipc.ConfigEntry {
	if s.sel < len(s.entries) {
		return s.entries[s.sel]
	}
	return ipc.ConfigEntry{}
}

func isBool(e ipc.ConfigEntry) bool { _, ok := e.Value.(bool); return ok }

func isEnum(e ipc.ConfigEntry) bool { _, ok := e.Value.(string); return ok && len(e.Enum) > 0 }

// notConnected is a change tried while there is no daemon to take it.
type notConnected struct{}

func (notConnected) Error() string { return textNotConnected }

// settingsPage is how far page up and down move.
const settingsPage = 8

// Update handles a key or a paste. Its keys are fixed: they are not in
// the key table, so no rebinding can take them.
func (s settingsScreen) Update(msg tea.Msg, d Daemon) (settingsScreen, tea.Cmd) {
	if s.editing {
		return s.editUpdate(msg, d)
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	e := s.cur()
	switch k.String() {
	case "esc":
		return settingsScreen{}, nil
	case "down", "j":
		s.move(1)
	case "up", "k":
		s.move(-1)
	case "pgdown", "ctrl+d":
		s.move(settingsPage)
	case "pgup", "ctrl+u":
		s.move(-settingsPage)
	case "home", "g":
		s.move(-len(s.entries))
	case "end", "G":
		s.move(len(s.entries))
	case "enter":
		return s.change(d, 1)
	case "space":
		if isBool(e) {
			return s.change(d, 1)
		}
	case "right":
		if isEnum(e) {
			return s.change(d, 1)
		}
	case "left":
		if isEnum(e) {
			return s.change(d, -1)
		}
	case "backspace", "delete":
		if e.Source == "override" {
			return s, s.call(d, e.Key, func(ctx context.Context) error { return d.ConfigReset(ctx, e.Key) })
		}
	}
	return s, nil
}

func (s *settingsScreen) move(delta int) {
	s.sel = min(max(s.sel+delta, 0), max(len(s.entries)-1, 0))
}

// change flips a switch, steps through a choice, or starts typing.
func (s settingsScreen) change(d Daemon, delta int) (settingsScreen, tea.Cmd) {
	e := s.cur()
	switch {
	case e.Key == "":
		return s, nil
	case isBool(e):
		v := "true"
		if e.Value.(bool) {
			v = "false"
		}
		return s, s.set(d, e.Key, v)
	case isEnum(e):
		i := slices.Index(e.Enum, e.Value.(string))
		n := len(e.Enum)
		return s, s.set(d, e.Key, e.Enum[((i+delta)%n+n)%n])
	}
	s.editing, s.editW = true, 0
	s.edit = form.NewField("", e.Text(), "", lipgloss.NewStyle())
	s.edit.Focus()
	return s, nil
}

func (s settingsScreen) editUpdate(msg tea.Msg, d Daemon) (settingsScreen, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			s.editing, s.err = false, ""
			return s, nil
		case "enter":
			return s, s.set(d, s.cur().Key, strings.TrimSpace(s.edit.Value()))
		}
	}
	var cmd tea.Cmd
	s.edit, cmd = s.edit.Update(msg)
	return s, cmd
}

func (s settingsScreen) set(d Daemon, key, value string) tea.Cmd {
	return s.call(d, key, func(ctx context.Context) error { return d.ConfigSet(ctx, key, value) })
}

// call runs one change on the daemon.
func (s settingsScreen) call(d Daemon, key string, do func(context.Context) error) tea.Cmd {
	return func() tea.Msg {
		if d == nil {
			return settingDoneMsg{key, notConnected{}}
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		return settingDoneMsg{key, do(ctx)}
	}
}

// done shows the daemon's answer. A refused value stays in the field so
// it can be fixed.
func (s settingsScreen) done(msg settingDoneMsg) settingsScreen {
	if msg.err != nil {
		s.err, s.errKey = msg.err.Error(), msg.key
		return s
	}
	s.err, s.errKey = "", ""
	if s.cur().Key == msg.key {
		s.editing = false
	}
	return s
}

// openSettings opens the screen and asks the daemon for the settings.
func (m Model) openSettings() (Model, tea.Cmd) {
	if m.d == nil {
		return m, m.showToast(toast{text: textNotConnected})
	}
	m.set = settingsScreen{open: true} // keys typed before the list comes go to the screen
	return m, m.fetchSettings(true)
}

func (m Model) fetchSettings(show bool) tea.Cmd {
	d := m.d
	if d == nil {
		return nil
	}
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		es, err := d.ConfigList(ctx)
		return configListMsg{es, show, err}
	})
}

func (m Model) gotSettings(msg configListMsg) (Model, tea.Cmd) {
	switch {
	case msg.err != nil && msg.show:
		m.set = settingsScreen{}
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	case msg.err == nil && m.set.open:
		m.set = m.set.withEntries(msg.es)
	}
	m.fitSettings()
	return m, nil
}

// settingsInput sends a key or a paste to the screen.
func (m Model) settingsInput(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	m.set, cmd = m.set.Update(msg, m.d)
	m.fitSettings()
	return m, m.cmd(cmd)
}
