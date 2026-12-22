package tui

import (
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// mouseMode is the reporting ui.mouse asks for: all motion gives hover.
func (m Model) mouseMode() tea.MouseMode {
	switch m.o.Settings.UI.Mouse {
	case "all":
		return tea.MouseModeAllMotion
	case "cell":
		return tea.MouseModeCellMotion
	}
	return tea.MouseModeNone
}

// mouse finds what is under the pointer in the layers the screen was
// drawn from, and acts on it. Every mouse action also has a key.
func (m Model) mouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	ms := msg.Mouse()
	kind, id := hit(m.compose(), ms.X, ms.Y)
	switch msg.(type) {
	case tea.MouseMotionMsg:
		m.arm(ms.X, ms.Y)
		m.hover = ""
		if id != "" && kind != "pane" {
			m.hover = kind + ":" + id
		}
	case tea.MouseWheelMsg:
		delta := 0
		switch ms.Button {
		case tea.MouseWheelDown:
			delta = 1
		case tea.MouseWheelUp:
			delta = -1
		}
		switch {
		case m.set.open && m.set.editing: // the field keeps its row
		case m.set.open:
			m.set.move(delta)
			m.fitSettings()
		case m.first.open:
		case m.add.open && m.add.list && m.add.dup == nil:
			m.listScroll(delta)
		case m.help:
			m.helpScroll(delta)
		case m.remove.open() || m.add.open || m.prompt.open() || m.menu.open() || m.upd.open:
		case kind == "pane" && id == "details":
			m.detTop = min(max(m.detTop+delta, 0), m.detailsMaxTop())
		case kind == "row" || kind == "pane" && id == "list":
			m.move(delta)
		}
	case tea.MouseClickMsg:
		if ms.Button == tea.MouseRight {
			return m.rightClick(kind, id, ms.X, ms.Y)
		}
		if ms.Button != tea.MouseLeft {
			return m, nil
		}
		wasOpen, promptWasOpen := m.remove.open(), m.prompt.open()
		m.arm(ms.X, ms.Y)
		m, cmd := m.click(kind, id)
		if m.remove.open() && !wasOpen {
			m.remove.armed, m.remove.openAt = false, [2]int{ms.X, ms.Y}
		}
		if m.prompt.open() && !promptWasOpen {
			m.prompt.armed, m.prompt.openAt = false, [2]int{ms.X, ms.Y}
		}
		return m, cmd
	}
	return m, nil
}

func (m Model) click(kind, id string) (Model, tea.Cmd) {
	switch {
	case m.set.open:
		return m.settingsClick(kind, id)
	case m.first.open:
		if kind == "modal" && id != "" {
			return m.firstRunClick(id)
		}
	case m.help:
		m.help = false
	case m.add.open:
		switch {
		case kind != "modal":
			m.add = addForm{}
		case id != "":
			return m.formClick(id)
		}
	case m.remove.open():
		switch {
		case kind != "modal":
			m.remove = removeModal{}
		case id != "" && m.remove.armed:
			return m.press(id)
		}
	case m.prompt.open():
		switch {
		case kind != "modal":
			m.prompt = prompt{}
		case id != "":
			return m.promptClick(id)
		}
	case m.menu.open():
		return m.menuClick(kind, id)
	case m.upd.open: // like the key help, a click closes it
		m.upd.open = false
	case kind == "row":
		if m.selectRow(id) {
			return m.rowClicked(id)
		}
	case kind == "detv":
		if i, err := strconv.Atoi(id); err == nil && i >= 0 && i < 3 {
			m.detView, m.detTop = i, 0
		}
	case kind == "tab":
		if i, err := strconv.Atoi(id); err == nil && i < m.tabsShown() {
			m.tab, m.selMoved = i, time.Time{}
		}
	case kind == "btn":
		return m.run(id)
	}
	return m, nil
}

// selectRow selects the job with id on the current tab, if it is there.
func (m *Model) selectRow(id string) bool {
	i := slices.IndexFunc(m.rows(), func(j *store.Job) bool { return j.ID == id })
	if i >= 0 {
		m.sel[m.slot()], m.selIx[m.slot()], m.selMoved = id, i, time.Time{}
	}
	return i >= 0
}

// detailsMaxTop is how far the details pane can scroll.
func (m Model) detailsMaxTop() int {
	l := m.layout()
	if l.details.w == 0 {
		return 0
	}
	_, body := m.detailsParts(l)
	return max(len(body)-(l.details.h-2-m.pinned()), 0)
}

// arm lets a dialog's buttons take clicks once the pointer is on another
// cell than the click that opened it.
func (m *Model) arm(x, y int) {
	if m.remove.open() && [2]int{x, y} != m.remove.openAt {
		m.remove.armed = true
	}
	if m.prompt.open() && [2]int{x, y} != m.prompt.openAt {
		m.prompt.armed = true
	}
	if m.menu.open() && [2]int{x, y} != m.menu.openAt {
		m.menu.armed = true
	}
}
