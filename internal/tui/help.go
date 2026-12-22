package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// helpPage is the key help's lines for a box at most maxW by maxH: one
// column when it fits, else two when they fit the width, else one column
// that scrolls, with page the lines shown at once (0 when it does not).
func (m Model) helpPage(maxW, maxH int) (lines []string, page int) {
	t := m.theme
	var rows []string
	kw := 0
	for _, d := range m.keyTable() {
		kw = max(kw, lipgloss.Width(strings.Join(d.keys, " ")))
	}
	for _, d := range m.keyTable() {
		rows = append(rows, " "+t.bold.Render(fmt.Sprintf("%-*s", kw, strings.Join(d.keys, " ")))+"  "+d.help)
	}
	note := " " + t.muted.Render(textShiftSelect)
	if len(rows)+4 <= maxH {
		return append(rows, "", note), 0
	}
	if half := (len(rows) + 1) / 2; half+4 <= maxH {
		cols := lipgloss.JoinHorizontal(lipgloss.Top, strings.Join(rows[:half], "\n"), "   ", strings.Join(rows[half:], "\n"))
		if lipgloss.Width(cols)+3 <= maxW {
			return append(strings.Split(cols, "\n"), "", note), 0
		}
	}
	return append(rows, "", note), max(maxH-3, 1)
}

// helpScrolls says the help does not fit and scrolls.
func (m Model) helpScrolls(l layout) bool {
	_, page := m.helpPage(l.w-2, l.h-2)
	return page > 0
}

// helpScroll moves the scrolling help by delta lines, within its text.
func (m *Model) helpScroll(delta int) {
	l := m.layout()
	lines, page := m.helpPage(l.w-2, l.h-2)
	m.helpTop = min(max(m.helpTop+delta, 0), max(len(lines)-page, 0))
}

// helpView lists every key from the key table.
func (m Model) helpView(maxW, maxH int) overlay {
	t := m.theme
	lines, page := m.helpPage(maxW, maxH)
	if page > 0 {
		top := min(m.helpTop, max(len(lines)-page, 0))
		lines = append(lines[top:min(top+page, len(lines))], " "+t.muted.Render(textHelpScroll))
	}
	w := 0
	for _, l := range lines {
		w = max(w, lipgloss.Width(l))
	}
	w = min(w+3, maxW)
	h := min(len(lines)+2, maxH)
	return overlay{body: pane(t, titleHelp, strings.Join(lines, "\n"), w, h, true)}
}
