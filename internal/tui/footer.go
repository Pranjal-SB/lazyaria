package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// hint is one footer key: the key, what it does, and the action it runs.
type hint struct{ key, label, action string }

// area is a clickable span of the footer: a layer id, the footer row it
// is on, its x and width.
type area struct {
	id      string
	y, x, w int
}

// hintPriority is the keys in the order they stay when they do not fit,
// most important first; ? lists them all.
var hintPriority = []string{actHelp, actQuit, actAdd, actToggle, actDetails, actOpen, actRemove, actRefresh, actSettings}

// hints are the keys the footer shows, first row first.
func (m Model) hints() []hint { return slices.Concat(m.layout().hints...) }

// allHints are the keys for the selected job, built from what the daemon
// says it allows, plus the ones that always work. narrow says enter
// opens the details pane.
func (m Model) allHints(narrow bool) []hint { return m.jobHints(m.selected(), narrow) }

// jobHints are allHints for job j, nil for none.
func (m Model) jobHints(j *store.Job, narrow bool) []hint {
	hs := []hint{{m.keyFor(actAdd), hintAdd, actAdd}}
	if j != nil {
		switch {
		case slices.Contains(j.Actions, daemon.ActPause):
			hs = append(hs, hint{m.keyFor(actToggle), hintPause, actToggle})
		case slices.Contains(j.Actions, daemon.ActResume):
			hs = append(hs, hint{m.keyFor(actToggle), hintResume, actToggle})
		}
		if slices.Contains(j.Actions, daemon.ActRefresh) {
			hs = append(hs, hint{m.keyFor(actRefresh), hintRefresh, actRefresh})
		}
		if slices.Contains(j.Actions, daemon.ActOpen) && j.Path != "" {
			hs = append(hs, hint{m.keyFor(actOpen), hintOpen, actOpen})
		}
		if slices.Contains(j.Actions, daemon.ActRemove) {
			hs = append(hs, hint{m.keyFor(actRemove), hintRemove, actRemove})
		}
		if narrow && m.o.Settings.UI.DetailsPosition != "hidden" {
			label := hintDetails
			if m.showDetails {
				label = hintCloseDetails
			}
			hs = append(hs, hint{m.keyFor(actDetails), label, actDetails})
		}
	}
	hs = append(hs, hint{m.keyFor(actSettings), hintSettings, actSettings},
		hint{m.keyFor(actHelp), hintHelp, actHelp}, hint{m.keyFor(actQuit), hintQuit, actQuit})
	// an action a binding left with no key has nothing to show
	return slices.DeleteFunc(hs, func(h hint) bool { return h.key == "" })
}

// hintsWidth is the cells hs take in the footer: a space before them,
// three between them and one after.
func hintsWidth(hs []hint) int {
	n := 2 + 3*max(len(hs)-1, 0)
	for _, h := range hs {
		n += lipgloss.Width(h.key) + 1 + lipgloss.Width(h.label)
	}
	return n
}

// widestHints are the most keys any job can bring, for the footer's height
// to hold still as the selection and its actions change.
func (m Model) widestHints(narrow bool, toggle string) []hint {
	j := &store.Job{Path: "-", Actions: []string{toggle, daemon.ActRefresh, daemon.ActOpen, daemon.ActRemove}}
	return m.jobHints(j, narrow)
}

// hintRows puts the keys on one row w cells wide, else on two with the
// second as full as it gets, so the first leaves the most room for the
// footer's text. When two rows are not enough it drops the least
// important key, keeping the order, until they fit; oneRow allows only
// the one row. A single key wider
// than the screen stays, cut off.
func hintRows(hs []hint, w int, oneRow bool) [][]hint {
	fits := func(hs []hint) bool { return hintsWidth(hs) <= w }
	for {
		if fits(hs) {
			return [][]hint{hs}
		}
		i := len(hs)
		for i > 1 && fits(hs[i-1:]) {
			i--
		}
		if !oneRow && i < len(hs) && fits(hs[:i]) {
			return [][]hint{hs[:i], hs[i:]}
		}
		if len(hs) == 1 {
			return [][]hint{hs}
		}
		rank := func(i int) int { return slices.Index(hintPriority, hs[i].action) }
		worst := 0
		for i := range hs {
			if rank(i) > rank(worst) {
				worst = i
			}
		}
		hs = slices.Delete(slices.Clone(hs), worst, worst+1)
	}
}

// hintView is a key in bold and its label muted, or bold under the pointer.
func (m Model) hintView(h hint) string {
	label := m.theme.muted.Render(h.label)
	if m.hover == layerBtn+h.action {
		label = m.theme.bold.Render(h.label)
	}
	return m.theme.bold.Render(h.key) + " " + label
}

// footerLeft is the connection error, else the toast, else the chip that
// says something failed, else the small-terminal hint. undoX is where
// the toast's undo key starts, or -1.
func (m Model) footerLeft(l layout) (s string, undoX, undoW int) {
	t := m.theme
	switch {
	case m.stopped:
		return t.warn.Render(fmt.Sprintf(fmtStoppedNote, m.keyFor(actQuit))), -1, 0
	case m.failures >= failuresShown && m.lastErr != nil:
		msg := m.lastErr.Error()
		if !strings.Contains(msg, "doctor") {
			msg = fmt.Sprintf(fmtDoctor, m.lastErr, m.o.Prog)
		}
		return t.bad.Render(msg), -1, 0
	case m.toast.text != "":
		return m.toastView()
	case m.summary.Attention > 0 && m.tab != tabProbIx:
		return t.bad.Render(t.G.icon(store.Error)+" ") + fmt.Sprintf(fmtChipFailed, m.summary.Attention), -1, 0
	case l.compact:
		return t.muted.Render(textTooSmall), -1, 0
	}
	return "", -1, 0
}

// overlayKeys is the key line of the dialog or input that has the
// keyboard, or "" when the list has it.
func (m Model) overlayKeys() string {
	switch {
	case m.set.open:
		return ""
	case m.first.open:
		return textFirstRunKeys
	case m.remove.open():
		return textRemoveKeys
	case m.add.open:
		return m.addKeys()
	case m.prompt.open():
		return textPromptKeys
	case m.menu.open():
		return textMenuKeys
	case m.help:
		if l := m.layout(); m.helpScrolls(l) {
			return textHelpScrollKeys
		}
		return textHelpKeys
	case m.upd.open:
		return textWhatsNewKeys
	case m.filter.focused:
		return textFilterKeys
	}
	return ""
}

// addKeys is the add form's key line for what has focus.
func (m Model) addKeys() string {
	f := m.add
	switch {
	case f.busy:
		return textAddBusyKeys
	case f.dup != nil:
		return textDupKeys
	case f.focus == stopLink && f.list:
		return textAddListKeys
	case f.focus == stopFile:
		return textAddFileKeys
	case m.o.LocalFiles:
		return textAddKeysFile
	}
	return textAddKeys
}

// footer lays out the keys at the right edge, on the rows the layout gave
// them, with the left text on the first row, and says where each
// clickable key is. A dialog's own key line replaces the keys, and a
// toast too long to sit beside them takes the whole first row.
func (m Model) footer(l layout) (string, []area) {
	rows := l.hints
	if len(rows) == 0 { // every key unbound: the row still holds the text
		rows = [][]hint{nil}
	}
	lines := make([]string, len(rows))
	if keys := m.overlayKeys(); keys != "" {
		left := " " + m.theme.muted.Render(keys)
		if m.toast.text != "" {
			s, _, _ := m.toastView()
			left = " " + s
		}
		lines[0] = fit(truncate(left, l.w, m.theme.G.ellipsis), l.w)
		for y := 1; y < len(lines); y++ {
			lines[y] = fit("", l.w)
		}
		return strings.Join(lines, "\n"), nil
	}
	var areas []area
	for y, hs := range rows {
		parts := make([]string, len(hs))
		for i, h := range hs {
			parts[i] = m.hintView(h)
		}
		right := strings.Join(parts, "   ") + " "
		var left string
		undoX, undoW := -1, 0
		if y == 0 {
			left, undoX, undoW = m.footerLeft(l)
			left = " " + left
			if m.toast.text != "" && lipgloss.Width(left) > l.w-lipgloss.Width(right)-2 {
				hs, parts, right = nil, nil, ""
			}
		}
		x := max(l.w-lipgloss.Width(right), 0) // keys wider than the screen start at its left edge
		for i, p := range parts {
			areas = append(areas, area{layerBtn + hs[i].action, y, x, lipgloss.Width(p)})
			x += lipgloss.Width(p) + 3
		}
		if y > 0 {
			lines[y] = fit("", l.w-lipgloss.Width(right)) + right
			continue
		}
		room := l.w - lipgloss.Width(right) - 2
		if left == " " {
			left = m.noticeLeft(room)
		}
		if lipgloss.Width(left) > room {
			left = truncate(left, max(room, 0), m.theme.G.ellipsis)
		}
		if undoX >= 0 && 1+undoX+undoW <= room {
			areas = append(areas, area{layerBtn + actUndo, 0, 1 + undoX, undoW})
		}
		lines[0] = fit(left, l.w-lipgloss.Width(right)) + right
	}
	return strings.Join(lines, "\n"), areas
}
