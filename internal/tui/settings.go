package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// settingsScreen lists the settings from the daemon and changes them
// through it. The daemon checks and saves each value, and its
// config.changed event brings the new list back.
type settingsScreen struct {
	open     bool
	local    bool // the daemon runs on this machine, so paths can be checked here
	entries  []ipc.ConfigEntry
	sel, top int // the selected entry; the first body line shown

	editing bool
	editKey string     // the setting being typed, whatever is selected meanwhile
	edit    form.Field // the value being typed
	editW   int        // the width the field was last given
	err     string     // the daemon's answer to the last change of errKey
	errKey  string

	br   browsersTab // the browsers tab, when Options.Browsers is set
	desk desktopTab  // the desktop tab, after it, when Options.Desktop is set
}

type (
	// configListMsg is the daemon's settings list; show opens the screen.
	configListMsg struct {
		seq  int // the request it answers; an older one is dropped
		es   []ipc.ConfigEntry
		show bool
		err  error
	}
	// settingDoneMsg is how a change of key went; prev is the value shown
	// before it, put back if the daemon refuses.
	settingDoneMsg struct {
		key  string
		prev any
		err  error
	}
)

// shownSettings leaves out key bindings, colors and the file's format
// version, which are edited in the config file, and settings nothing
// reads yet.
func shownSettings(es []ipc.ConfigEntry) []ipc.ConfigEntry {
	var out []ipc.ConfigEntry
	for _, e := range es {
		if sec, _, ok := strings.Cut(e.Key, "."); ok && sec != "keys" && sec != "theme" && !config.Unused(e.Key) {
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
// the key table, so no rebinding can take them. Only a key the screen
// does not use runs act, the action the key table gives it, which can
// move between the sections as on the main screen.
func (s settingsScreen) Update(msg tea.Msg, d Daemon, act string) (settingsScreen, tea.Cmd) {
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
			return s, s.call(d, e.Key, nil, func(ctx context.Context) error { return d.ConfigReset(ctx, e.Key) })
		}
	default:
		switch act {
		case actNextTab:
			s.switchTab(1)
		case actPrevTab:
			s.switchTab(-1)
		}
	}
	return s, nil
}

// settingsOwnKeys are the keys Update handles before it asks the key table.
var settingsOwnKeys = []string{"esc", "down", "j", "up", "k", "pgdown", "ctrl+d", "pgup", "ctrl+u",
	"home", "g", "end", "G", "enter", "space", "right", "left", "backspace", "delete"}

// tabKey is the first key bound to action that the screen passes on, as
// its key line shows it; "" when there is none.
func (m Model) tabKey(action string) string {
	for _, d := range m.keyTable() {
		if d.action == action {
			for _, k := range d.keys {
				if !slices.Contains(settingsOwnKeys, k) {
					return k
				}
			}
		}
	}
	return ""
}

// move selects the setting delta rows away, within its section.
func (s *settingsScreen) move(delta int) {
	switch {
	case s.br.on:
		s.br.sel = min(max(s.br.sel+delta, 0), max(len(s.br.rows)-1, 0))
		return
	case s.desk.on:
		s.desk.sel = min(max(s.desk.sel+delta, 0), max(len(s.desk.rows)-1, 0))
		return
	}
	lo, hi := s.section()
	s.sel = min(max(s.sel+delta, lo), max(hi-1, lo))
}

// sections are the sections shown, one tab each, in the daemon's order,
// and the browsers, then the desktop, last when they are offered.
func (s settingsScreen) sections() []string {
	var out []string
	for _, e := range s.entries {
		if sec := settingSection(e.Key); !slices.Contains(out, sec) {
			out = append(out, sec)
		}
	}
	if s.br.offered {
		out = append(out, tabBrowsers)
	}
	if s.desk.offered {
		out = append(out, tabDesktop)
	}
	return out
}

// tab is the tab of the selected setting's section.
func (s settingsScreen) tab() int {
	switch {
	case s.br.on:
		return slices.Index(s.sections(), tabBrowsers)
	case s.desk.on:
		return slices.Index(s.sections(), tabDesktop)
	}
	return max(slices.Index(s.sections(), settingSection(s.cur().Key)), 0)
}

// section is where the selected setting's section starts and ends in
// the list; the daemon lists a section's settings together.
func (s settingsScreen) section() (lo, hi int) {
	sec := settingSection(s.cur().Key)
	lo = slices.IndexFunc(s.entries, func(e ipc.ConfigEntry) bool { return settingSection(e.Key) == sec })
	if lo < 0 {
		return 0, 0
	}
	hi = lo
	for hi < len(s.entries) && settingSection(s.entries[hi].Key) == sec {
		hi++
	}
	return lo, hi
}

// showTab selects the first setting of tab i.
func (s *settingsScreen) showTab(i int) {
	secs := s.sections()
	if i < 0 || i >= len(secs) {
		return
	}
	s.br.on, s.desk.on = s.br.offered && secs[i] == tabBrowsers, s.desk.offered && secs[i] == tabDesktop
	switch {
	case s.br.on:
		s.br.sel = 0
		return
	case s.desk.on:
		s.desk.sel = 0
		return
	}
	s.sel = slices.IndexFunc(s.entries, func(e ipc.ConfigEntry) bool { return settingSection(e.Key) == secs[i] })
	s.top = 0
}

// switchTab goes delta tabs on, round from the last to the first.
func (s *settingsScreen) switchTab(delta int) {
	if n := len(s.sections()); n > 0 {
		s.showTab(((s.tab()+delta)%n + n) % n)
	}
}

// change flips a switch, steps through a choice, or starts typing.
func (s settingsScreen) change(d Daemon, delta int) (settingsScreen, tea.Cmd) {
	e := s.cur()
	switch {
	case e.Key == "":
		return s, nil
	case isBool(e):
		return s.apply(d, !e.Value.(bool))
	case isEnum(e):
		i := slices.Index(e.Enum, e.Value.(string))
		n := len(e.Enum)
		return s.apply(d, e.Enum[((i+delta)%n+n)%n])
	}
	s.editing, s.editW, s.editKey = true, 0, e.Key
	s.edit = form.NewField("", e.Text(), "", lipgloss.NewStyle())
	s.edit.Focus()
	return s, nil
}

// apply shows the new value at once and sends it, so a second press
// before the new list comes steps on from this one.
func (s settingsScreen) apply(d Daemon, v any) (settingsScreen, tea.Cmd) {
	e := s.cur()
	s.entries = slices.Clone(s.entries)
	s.entries[s.sel].Value = v
	return s, s.call(d, e.Key, e.Value, func(ctx context.Context) error {
		return d.ConfigSet(ctx, e.Key, ipc.ConfigEntry{Value: v}.Text())
	})
}

func (s settingsScreen) editUpdate(msg tea.Msg, d Daemon) (settingsScreen, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			s.editing, s.err = false, ""
			return s, nil
		case "enter":
			v := strings.TrimSpace(s.edit.Value())
			if s.editKey == "downloads.dir" {
				v = expandHome(v)
			}
			if p := s.pathProblem(s.editKey, v); p != "" {
				s.err, s.errKey = p, s.editKey
				return s, nil
			}
			if i := slices.IndexFunc(s.entries, func(e ipc.ConfigEntry) bool { return e.Key == s.editKey }); i >= 0 && s.entries[i].Text() == v {
				s.editing, s.err = false, "" // the same value: saving it would only pin it as an override
				return s, nil
			}
			key := s.editKey
			return s, s.call(d, key, nil, func(ctx context.Context) error { return d.ConfigSet(ctx, key, v) })
		}
	}
	var cmd tea.Cmd
	s.edit, cmd = s.edit.Update(msg)
	return s, cmd
}

// pathProblem says in plain words why v cannot be the path setting key
// takes, or "" when it can. Only a daemon on this machine is checked: a
// remote one sees other files.
func (s settingsScreen) pathProblem(key, v string) string {
	if !s.local || v == "" {
		return ""
	}
	p := expandHome(v)
	st, err := os.Stat(p)
	switch key {
	case "downloads.dir":
		switch {
		case err != nil:
			return fmt.Sprintf(fmtNoFolder, v)
		case !st.IsDir():
			return fmt.Sprintf(fmtNotFolder, v)
		}
	case "network.ca_certificate", "engine.attach_secret_file":
		if err != nil || st.IsDir() {
			return fmt.Sprintf(fmtNoFile, v)
		}
	case "engine.aria2c_path", "video.ytdlp_path":
		if _, lerr := exec.LookPath(p); lerr != nil {
			return fmt.Sprintf(fmtNoProgram, v)
		}
	}
	return ""
}

// call runs one change on the daemon.
func (s settingsScreen) call(d Daemon, key string, prev any, do func(context.Context) error) tea.Cmd {
	return func() tea.Msg {
		if d == nil {
			return settingDoneMsg{key, prev, notConnected{}}
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		return settingDoneMsg{key, prev, do(ctx)}
	}
}

// done shows the daemon's answer. A refused value stays in the field so
// it can be fixed.
func (s settingsScreen) done(msg settingDoneMsg) settingsScreen {
	if msg.err != nil {
		s.err, s.errKey = msg.err.Error(), msg.key
		if i := slices.IndexFunc(s.entries, func(e ipc.ConfigEntry) bool { return e.Key == msg.key }); i >= 0 && msg.prev != nil {
			s.entries = slices.Clone(s.entries)
			s.entries[i].Value = msg.prev
		}
		return s
	}
	s.err, s.errKey = "", ""
	if s.editKey == msg.key {
		s.editing = false
	}
	return s
}

// openSettings opens the screen and asks the daemon for the settings.
func (m Model) openSettings() (Model, tea.Cmd) {
	if m.d == nil {
		return m, m.showToast(toast{text: textNotConnected})
	}
	m.set = settingsScreen{open: true, local: m.o.LocalFiles, br: browsersTab{offered: m.o.Browsers != nil},
		desk: desktopTab{offered: m.o.Desktop != nil}} // keys typed before the list comes go to the screen
	cmd := m.fetchSettings(true) // before m is returned: it counts the request
	return m, tea.Batch(cmd, m.readBrowsers(), m.readDesktop())
}

func (m *Model) fetchSettings(show bool) tea.Cmd {
	d := m.d
	if d == nil {
		return nil
	}
	m.listSeq++
	seq := m.listSeq
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		es, err := d.ConfigList(ctx)
		return configListMsg{seq, es, show, err}
	})
}

func (m Model) gotSettings(msg configListMsg) (Model, tea.Cmd) {
	if msg.seq < m.listSeq {
		return m, nil // a newer list is on its way
	}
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
	act := ""
	k, isKey := msg.(tea.KeyPressMsg)
	if isKey {
		act = m.actionFor(k.String())
	}
	switch {
	case isKey && m.set.br.on:
		return m.browsersInput(k, act)
	case isKey && m.set.desk.on:
		return m.desktopInput(k, act)
	}
	m.set, cmd = m.set.Update(msg, m.d, act)
	m.fitSettings()
	// A tab key may have come here from another tab.
	return m, tea.Batch(m.cmd(cmd), m.readTab())
}
