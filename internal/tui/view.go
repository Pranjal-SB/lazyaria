package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Hit-test layer ids are "<kind>:<id>".
const (
	layerRow     = "row:"
	layerTab     = "tab:"
	layerBtn     = "btn:"
	layerPane    = "pane:"
	layerDetView = "detv:"
	layerModal   = "modal:" // alone: the dialog's background
)

// Layer depths. Hit-test layers lie under the drawn screen (z 0), so they
// are never seen; Hit still finds the top-most one with an id.
const (
	zPane = -30 + iota
	zRow
	zModal
	zModalBtn
	zDrawn   = 0
	zOverlay = 1
)

// View draws the screen from the same layers that mouse hit tests use.
func (m Model) View() tea.View {
	defer logPanic(m.o.CrashDir)
	out := m.compose().Render()
	if _, h := m.size(); strings.Count(out, "\n") >= h { // too short for the list: cut the rest, as the terminal would
		out = strings.Join(strings.SplitN(out, "\n", h+1)[:h], "\n")
	}
	v := tea.NewView(out)
	v.AltScreen = true
	v.MouseMode = m.mouseMode()
	v.WindowTitle = m.title()
	return v
}

// compose lays out the screen for drawing and hit tests.
func (m Model) compose() *lipgloss.Compositor { return lipgloss.NewCompositor(m.layers()...) }

// layers are the screen's layers: the drawn lines, and blank layers with
// ids over the parts a click can reach.
func (m Model) layers() []*lipgloss.Layer {
	if m.set.open {
		return m.settingsLayers()
	}
	l := m.layout()
	var hits []*lipgloss.Layer
	hitBox := func(id string, x, y, w, h, z int) {
		hits = append(hits, lipgloss.NewLayer(blank(w, h)).ID(id).X(x).Y(y).Z(z))
	}

	tabsLine, rule, spans := m.tabsLine(l.w)
	if m.filter.on {
		tabsLine, rule = m.filterLine(l.w)
		spans = nil
	}
	for i, s := range spans {
		hitBox(layerTab+strconv.Itoa(i), s[0], 2, s[1], 1, zRow)
	}

	rows := m.rows()
	top := m.top[m.slot()]
	var body []string
	for k, j := range m.listRows(l, rows, top) {
		body = append(body, j)
		y := l.list.y + 1 + k*l.stride()
		hitBox(layerRow+rows[top+k].ID, l.list.x+1, y, l.list.w-2, l.rowH(), zRow)
	}
	listBody := strings.Join(body, strings.Repeat("\n", l.stride()-l.rowH()+1))
	if len(rows) == 0 {
		listBody = m.emptyView(l.list.w-2, l.list.h-2)
	}
	list := pane(m.theme, m.listTitle(), listBody, l.list.w, l.list.h, true)
	hitBox(layerPane+"list", l.list.x, l.list.y, l.list.w, l.list.h, zPane)
	panes := list
	if d := l.details; d.w > 0 {
		det := pane(m.theme, titleDetails, m.detailsView(l), d.w, d.h, false)
		hitBox(layerPane+"details", d.x, d.y, d.w, d.h, zPane)
		if j := m.selected(); j != nil && isTorrent(j) {
			x := d.x + 2
			for i, w := range m.detTabWidths() {
				hitBox(layerDetView+strconv.Itoa(i), x, d.y+1, w, 1, zRow)
				x += w + detTabGap
			}
		}
		if d.y == l.list.y {
			panes = lipgloss.JoinHorizontal(lipgloss.Top, list, det)
		} else {
			panes = list + "\n" + det
		}
	}

	foot, areas := m.footer(l)
	for _, a := range areas {
		// a key cut off below or right of the screen cannot be clicked
		if l.footY+a.y < l.h && a.x+a.w <= l.w {
			hitBox(a.id, a.x, l.footY+a.y, a.w, 1, zRow)
		}
	}

	screen := strings.Join([]string{m.topBar(l.w), "", tabsLine, rule, panes, foot}, "\n")
	layers := append(hits, lipgloss.NewLayer(screen).Z(zDrawn))
	if ov := m.overlay(l); ov.body != "" {
		w, h := lipgloss.Width(ov.body), lipgloss.Height(ov.body)
		x, y := max((l.w-w)/2, 0), max((l.h-h)/2, 0)
		layers = append(layers, lipgloss.NewLayer(ov.body).X(x).Y(y).Z(zOverlay),
			lipgloss.NewLayer(blank(w, h)).ID(layerModal).X(x).Y(y).Z(zModal))
		for _, a := range ov.hits {
			layers = append(layers, lipgloss.NewLayer(blank(a.w, a.h)).ID(a.id).X(x+a.x).Y(y+a.y).Z(zModalBtn))
		}
	}
	if m.menu.open() {
		layers = append(layers, m.menuLayers(l)...)
	}
	return layers
}

// overlay is the dialog or help drawn over the screen, if one is open.
func (m Model) overlay(l layout) overlay {
	switch {
	case m.first.open:
		return m.firstRunView(l.w-2, l.h-2)
	case m.remove.open():
		return m.removeView(l.w - 2)
	case m.add.open:
		return m.formView(l.w - 2)
	case m.prompt.open():
		return m.promptView(l.w - 2)
	case m.help:
		return m.helpView(l.w-2, l.h-2)
	case m.upd.open:
		return m.whatsNewView(l.w-2, l.h-2)
	}
	return overlay{}
}

// hit is the kind and id of the top-most layer with an id at x, y:
// ("row", job id), ("tab", "2"), ("btn", action), ("pane", "list").
func hit(c *lipgloss.Compositor, x, y int) (kind, id string) {
	kind, id, _ = strings.Cut(c.Hit(x, y).ID(), ":")
	return kind, id
}
