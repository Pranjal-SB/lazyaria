package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// helpView lists every key from the key table, in two columns when one
// is too tall for the screen.
func (m Model) helpView(maxW, maxH int) overlay {
	t := m.theme
	var keys []string
	kw := 0
	for _, d := range m.keyTable() {
		kw = max(kw, lipgloss.Width(strings.Join(d.keys, " ")))
	}
	for _, d := range m.keyTable() {
		keys = append(keys, " "+t.bold.Render(fmt.Sprintf("%-*s", kw, strings.Join(d.keys, " ")))+"  "+d.help)
	}
	if len(keys)+4 > maxH {
		half := (len(keys) + 1) / 2
		left := strings.Join(keys[:half], "\n")
		keys = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, "   ", strings.Join(keys[half:], "\n")), "\n")
	}
	lines := append(keys, "", " "+t.muted.Render(textShiftSelect))
	w := 0
	for _, l := range lines {
		w = max(w, lipgloss.Width(l))
	}
	w = min(w+3, maxW)
	h := min(len(lines)+2, maxH)
	return overlay{body: pane(t, titleHelp, strings.Join(lines, "\n"), w, h, true)}
}
