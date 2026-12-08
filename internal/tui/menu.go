package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

const layerMenu = "menu:" // alone: the menu's border

// menu is the right-click menu on a row. It acts on the job captured
// when it opened, and lists only what that job allows. Each item runs
// the same action as its key, which it shows.
type menu struct {
	jobID       string // "" while closed
	title       string
	items       []menuItem
	x, y, focus int
	// Like the dialogs, a menu opened by a click ignores clicks on its
	// items until the pointer leaves that cell.
	armed  bool
	openAt [2]int
}

// menuItem runs action. A pause or resume item also names the daemon
// action it showed (act), and runs exactly that.
type menuItem struct{ action, label, key, act string }

func (mu menu) open() bool { return mu.jobID != "" }

// menuItems are what j allows, in a fixed order, plus copying, which
// the client does itself.
func (m Model) menuItems(j *store.Job) []menuItem {
	var out []menuItem
	add := func(a, label string) { out = append(out, menuItem{a, label, m.keyFor(a), ""}) }
	switch {
	case allows(j, daemon.ActPause):
		out = append(out, menuItem{actToggle, menuPause, m.keyFor(actToggle), daemon.ActPause})
	case allows(j, daemon.ActResume):
		out = append(out, menuItem{actToggle, menuResume, m.keyFor(actToggle), daemon.ActResume})
	}
	if allows(j, daemon.ActMove) {
		add(actMoveTop, menuMoveTop)
		add(actMoveUp, menuMoveUp)
		add(actMoveDown, menuMoveDown)
		add(actMoveBottom, menuMoveBottom)
	}
	if allows(j, daemon.ActStopSeeding) {
		add(actStopSeeding, menuStopSeeding)
	}
	if allows(j, daemon.ActRefresh) {
		add(actRefresh, menuRefresh)
	}
	if allows(j, daemon.ActOpen) && j.Path != "" {
		add(actOpen, menuOpen)
	}
	if allows(j, daemon.ActOpenFolder) {
		add(actOpenFolder, menuOpenFolder)
	}
	if len(j.URIs) > 0 {
		add(actCopyLink, menuCopyLink)
	}
	if j.Path != "" || j.Dir != "" {
		add(actCopyPath, menuCopyPath)
	}
	if allows(j, daemon.ActLimit) {
		add(actLimit, menuLimit)
	}
	if allows(j, daemon.ActSeedLimits) {
		add(actSeedLimits, menuSeedLimits)
	}
	if allows(j, daemon.ActFirstLast) {
		if firstLastOn(j) {
			add(actFirstLast, menuFirstLastOff)
		} else {
			add(actFirstLast, menuFirstLastOn)
		}
	}
	if allows(j, daemon.ActRemove) {
		add(actRemove, menuRemove)
	}
	return out
}

// jobByID is the job with id in the list or the filter's results, or nil.
// A result can be an old download the loaded list does not hold.
func (m Model) jobByID(id string) *store.Job {
	for _, jobs := range [][]*store.Job{m.jobs, m.filter.results} {
		if i := slices.IndexFunc(jobs, func(j *store.Job) bool { return j.ID == id }); i >= 0 {
			return jobs[i]
		}
	}
	return nil
}

// rightClick selects the row under the pointer and opens its menu there.
func (m Model) rightClick(kind, id string, x, y int) (Model, tea.Cmd) {
	if m.set.open || m.first.open || m.remove.open() || m.add.open || m.prompt.open() || m.help || m.upd.open {
		return m, nil
	}
	m.menu = menu{}
	if kind != "row" || !m.selectRow(id) {
		return m, nil
	}
	if j := m.jobByID(id); j != nil {
		if items := m.menuItems(j); len(items) > 0 {
			m.menu = menu{jobID: j.ID, title: fmt.Sprintf(fmtNum, j.Num), items: items, x: x, y: y, openAt: [2]int{x, y}}
		}
	}
	return m, nil
}

func (m Model) menuKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	mu := &m.menu
	switch k.String() {
	case "up", "k", "shift+tab":
		mu.focus = (mu.focus + len(mu.items) - 1) % len(mu.items)
	case "down", "j", "tab":
		mu.focus = (mu.focus + 1) % len(mu.items)
	case "enter", "space":
		return m.runMenu(mu.items[mu.focus].action)
	case "esc":
		m.menu = menu{}
	}
	return m, nil
}

// runMenu closes the menu and runs action on the job it was opened on.
// Pause or resume is the one the item showed, even if the job changed
// since; the daemon refuses it when it no longer applies.
func (m Model) runMenu(action string) (Model, tea.Cmd) {
	mu := m.menu
	m.menu = menu{}
	j := m.jobByID(mu.jobID)
	if i := slices.IndexFunc(mu.items, func(it menuItem) bool { return it.action == action }); i >= 0 && mu.items[i].act != "" {
		if j == nil {
			return m, nil
		}
		return m, m.pauseResume(j.ID, mu.items[i].act)
	}
	return m.jobAction(action, j)
}

// menuClick runs the item under the pointer; a click outside closes.
func (m Model) menuClick(kind, id string) (Model, tea.Cmd) {
	switch {
	case kind+":" != layerMenu:
		m.menu = menu{}
	case id != "" && m.menu.armed:
		return m.runMenu(id)
	}
	return m, nil
}

// menuLayers draw the menu at its corner, moved left and up so it stays
// on the screen, and the hit-test layers of its items.
func (m Model) menuLayers(l layout) []*lipgloss.Layer {
	t, mu := m.theme, m.menu
	lw, kw := 0, 0
	for _, it := range mu.items {
		lw, kw = max(lw, lipgloss.Width(it.label)), max(kw, lipgloss.Width(it.key))
	}
	w, h := lw+kw+7, len(mu.items)+2 // border, a cell of padding each side, three between
	var lines []string
	for i, it := range mu.items {
		s := fmt.Sprintf(" %-*s   %*s ", lw, it.label, kw, it.key)
		switch {
		case i == mu.focus:
			s = t.accent.Bold(true).Reverse(true).Render(s)
		case m.hover == layerMenu+it.action:
			s = t.bold.Render(s)
		}
		lines = append(lines, s)
	}
	x, y := max(min(mu.x, l.w-w), 0), max(min(mu.y, l.h-h), 0)
	body := pane(t, mu.title, strings.Join(lines, "\n"), w, h, true)
	out := []*lipgloss.Layer{
		lipgloss.NewLayer(body).X(x).Y(y).Z(zOverlay),
		lipgloss.NewLayer(blank(w, h)).ID(layerMenu).X(x).Y(y).Z(zModal),
	}
	for i, it := range mu.items {
		out = append(out, lipgloss.NewLayer(blank(w-2, 1)).ID(layerMenu+it.action).X(x+1).Y(y+1+i).Z(zModalBtn))
	}
	return out
}

// lastClick is the row a left click last landed on, to tell a double click.
type lastClick struct {
	id string
	at time.Time
}

// rowClicked tells a double click on a row from a single one. A double
// click opens a finished file like o; on any other download it opens the
// details, so a stray double click never stops or removes anything.
func (m Model) rowClicked(id string) (Model, tea.Cmd) {
	now := m.now()
	within := time.Duration(m.o.Settings.UI.DoubleClickMS) * time.Millisecond
	if m.click1.id != id || now.Sub(m.click1.at) > within {
		m.click1 = lastClick{id, now}
		return m, nil
	}
	m.click1 = lastClick{}
	j := m.jobByID(id)
	if allows(j, daemon.ActOpen) && j.Path != "" {
		return m, m.openFile(j)
	}
	if m.layout().narrow() && m.o.Settings.UI.DetailsPosition != "hidden" {
		m.showDetails = true
	}
	return m, nil
}
