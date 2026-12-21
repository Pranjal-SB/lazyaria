package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/desktop"
)

// DesktopSetup adds lazyaria to the desktop. nil hides the Desktop tab
// and the first-run choice.
type DesktopSetup interface {
	Status() []desktop.Status
	Install(parts ...desktop.Part) ([]desktop.Status, error)
	Uninstall(parts ...desktop.Part) ([]desktop.Status, error)
	Session() bool // a graphical session runs; the first-run screen asks only then
}

// layerDesk is the hit-test id of a row of the Desktop tab.
const layerDesk = "desk:"

// desktopTab is the settings screen's Desktop tab. Like the Browsers
// tab it lists things to turn on or off, not settings.
type desktopTab struct {
	offered bool // Options.Desktop is set: the tab exists
	on      bool // the tab is the one shown
	rows    []desktop.Status
	sel     int
}

type (
	// deskStatusMsg is the desktop's state, read when the screen opens.
	deskStatusMsg struct{ rows []desktop.Status }
	// deskDoneMsg is how a turn on or off went, with the state after it.
	deskDoneMsg struct {
		rows []desktop.Status
		text string
		bad  bool
	}
)

func (m Model) readDesktop() tea.Cmd {
	d := m.o.Desktop
	if d == nil {
		return nil
	}
	return m.cmd(func() tea.Msg { return deskStatusMsg{d.Status()} })
}

// readTab reads what the shown tab lists, when it is not a setting.
func (m Model) readTab() tea.Cmd {
	switch {
	case m.set.br.on:
		return m.readBrowsers()
	case m.set.desk.on:
		return m.readDesktop()
	}
	return nil
}

// deskOn says whether a state is a turned-on one, which enter turns off.
func deskOn(s desktop.State) bool { return s == desktop.Installed || s == desktop.Default }

// installDesktop turns parts on and says how it went, in one line: what
// worked, then the first error, after which it stops.
func installDesktop(d DesktopSetup, parts []desktop.Part) (text string, bad bool) {
	var out []string
	for _, p := range parts {
		if _, err := d.Install(p); err != nil {
			return strings.Join(append(out, err.Error()), "; "), true
		}
		out = append(out, deskToasts[p][0])
	}
	return strings.Join(out, "; "), false
}

// toggleDesktop turns the selected row on, or off when it is on.
func (m Model) toggleDesktop() (Model, tea.Cmd) {
	t := &m.set.desk
	if m.o.Desktop == nil || m.deskBusy || t.sel >= len(t.rows) {
		return m, nil
	}
	s := t.rows[t.sel]
	m.deskBusy = true
	d, off := m.o.Desktop, deskOn(s.State)
	return m, m.cmd(func() tea.Msg {
		var err error
		if off {
			_, err = d.Uninstall(s.Part)
		} else {
			_, err = d.Install(s.Part)
		}
		done := deskDoneMsg{rows: d.Status()} // what is on disk now, whatever the call said
		switch {
		case err != nil:
			done.text, done.bad = err.Error(), true
		case off:
			done.text = deskToasts[s.Part][1]
		default:
			done.text = deskToasts[s.Part][0]
		}
		return done
	})
}

func (m Model) gotDesktop(rows []desktop.Status) Model {
	t := &m.set.desk
	var id desktop.Part
	if t.sel < len(t.rows) {
		id = t.rows[t.sel].Part
	}
	t.rows = rows
	if i := slices.IndexFunc(rows, func(r desktop.Status) bool { return r.Part == id }); i >= 0 {
		t.sel = i
	}
	t.sel = min(t.sel, max(len(rows)-1, 0))
	return m
}

func (m Model) desktopDone(msg deskDoneMsg) (Model, tea.Cmd) {
	m = m.gotDesktop(msg.rows)
	m.deskBusy = false
	if msg.text == "" {
		return m, nil
	}
	return m, m.showToast(toast{text: msg.text, bad: msg.bad})
}

func (m Model) desktopInput(k tea.KeyPressMsg, act string) (Model, tea.Cmd) {
	return m.rowsInput(k, act, len(m.set.desk.rows), Model.toggleDesktop)
}

// desktopBody lays out the tab's body like browsersBody: a line per
// row, and under the selected one its reason and fix.
func (m Model) desktopBody(w, h int) (lines []string, rowAt []int, first int) {
	t, d := m.theme, m.set.desk
	if len(d.rows) == 0 {
		return []string{"  " + t.muted.Render(textNoDesktop)}, nil, 0
	}
	nameW := 0
	for _, r := range d.rows {
		nameW = max(nameW, lipgloss.Width(deskNames[r.Part]))
	}
	nameW = min(nameW, max(w/2, 12))
	rowAt = make([]int, len(d.rows))
	blockEnd := 0
	for i, r := range d.rows {
		rowAt[i] = len(lines)
		name := fit(truncate(deskNames[r.Part], nameW, t.G.ellipsis), nameW)
		state := deskStates[r.State]
		if state == "" {
			state = string(r.State)
		}
		state = truncate(state, max(w-nameW-6, 0), t.G.ellipsis)
		head := "  " + name + "  "
		if i == d.sel {
			head = t.accent.Bold(true).Render(t.G.sel+" "+name) + "  "
		}
		style := lipgloss.NewStyle()
		switch {
		case deskOn(r.State):
			style = t.accent
		case r.State == desktop.Broken:
			style = t.bad
		}
		lines = append(lines, head+style.Render(state))
		if i != d.sel {
			continue
		}
		for _, s := range []string{r.Detail, r.Fix} {
			for _, l := range strings.Split(ansi.Wordwrap(s, max(w-6, 1), ""), "\n") {
				if l != "" {
					lines = append(lines, "    "+t.muted.Render(l))
				}
			}
		}
		blockEnd = len(lines)
	}
	first = max(min(rowAt[d.sel], blockEnd-h), 0)
	return lines, rowAt, first
}

// desktopLayers draws the settings screen with the Desktop tab shown.
func (m Model) desktopLayers() []*lipgloss.Layer {
	w, h := m.size()
	lines, rowAt, first := m.desktopBody(w-2, settingsBodyH(h))
	ids := make([]string, len(m.set.desk.rows))
	for i, r := range m.set.desk.rows {
		ids[i] = string(r.Part)
	}
	busy := ""
	if m.deskBusy {
		busy = textDesktopBusy
	}
	return m.rowsScreen(lines, rowAt, first, layerDesk, ids, textDesktopKeys, busy)
}
