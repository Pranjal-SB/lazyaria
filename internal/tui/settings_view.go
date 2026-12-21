package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/desktop"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// Hit-test ids of the settings screen: a row, and the value in it.
const (
	layerSet    = "set:"
	layerSetVal = "setv:"
)

const (
	settingsNameMax = 28 // the name column's widest
	settingsSrcW    = 19 // "override (restart)"
	settingsTop     = 2  // the lines above the box: the tabs and their rule
)

// What a body line of the settings screen holds.
const (
	lineValue = iota // a setting's name, value and source
	lineHelp
	lineErr
)

type setLine struct{ entry, kind, part int }

// settingNote is the whole of a setting's description: what it does, then
// when it applies, then its key.
func settingNote(e ipc.ConfigEntry, prog string) string {
	note := e.Help
	if !e.Live {
		note += " " + fmt.Sprintf(fmtRestartNote, prog)
	}
	if _, ok := settingLabels[e.Key]; ok {
		note += " " + fmt.Sprintf(fmtSettingKey, e.Key)
	}
	return note
}

// settingsLines lays out the body w cells wide for the selected setting's
// section: a value line and a description line per setting, the selected
// one's description in full, an error line under it when it was refused.
// spans[i] is where setting i's lines start and end; rows[i] is its value
// line. Settings of other sections have no lines. Only the lines shown get
// drawn.
func (s settingsScreen) settingsLines(w int, prog string) (lines []setLine, spans [][2]int, rows []int) {
	spans, rows = make([][2]int, len(s.entries)), make([]int, len(s.entries))
	lo, hi := s.section()
	for i := lo; i < hi; i++ {
		start := len(lines)
		rows[i] = len(lines)
		lines = append(lines, setLine{i, lineValue, 0})
		n := 1
		if i == s.sel {
			n = len(wrapNote(settingNote(s.entries[i], prog), w-4))
		}
		for part := range n {
			lines = append(lines, setLine{i, lineHelp, part})
		}
		if s.err != "" && s.errKey == s.entries[i].Key {
			lines = append(lines, setLine{i, lineErr, 0})
		}
		spans[i] = [2]int{start, len(lines)}
	}
	return lines, spans, rows
}

func wrapNote(s string, w int) []string {
	return strings.Split(ansi.Wordwrap(s, max(w, 1), ""), "\n")
}

func settingSection(key string) string { s, _, _ := strings.Cut(key, "."); return s }

func settingName(key string) string { _, n, _ := strings.Cut(key, "."); return n }

// settingLabel is the name a setting shows: a plain one when it has one.
func settingLabel(key string) string {
	if l, ok := settingLabels[key]; ok {
		return l
	}
	return settingName(key)
}

// sectionLabel is the name a tab shows.
func sectionLabel(sec string) string {
	if l, ok := sectionLabels[sec]; ok {
		return l
	}
	return sec
}

// settingsTabs draws a tab per section, and the rule under them with a
// heavy part under the selected one. When they do not all fit, the tabs
// around the selected one show, with an ellipsis for the others.
// spans[i] is tab i's x and width; a tab not drawn has width 0.
func (m Model) settingsTabs(w int) (line, rule string, spans [][2]int) {
	t, cur := m.theme, m.set.tab()
	var secs []string
	for _, sec := range m.set.sections() {
		secs = append(secs, sectionLabel(sec))
	}
	const gap = "   "
	ell := lipgloss.Width(t.G.ellipsis)
	spans = make([][2]int, len(secs))
	width := func(lo, hi int) int { // tabs lo to hi-1, and an ellipsis for each side left out
		n := 2
		for i := lo; i < hi; i++ {
			n += lipgloss.Width(secs[i]) + len(gap)
		}
		if lo > 0 {
			n += ell + len(gap)
		}
		if hi < len(secs) {
			n += ell
		}
		return n
	}
	lo, hi := cur, min(cur+1, len(secs))
	for lo > 0 && width(lo-1, hi) <= w {
		lo--
	}
	for hi < len(secs) && width(lo, hi+1) <= w {
		hi++
	}
	var b, r strings.Builder
	b.WriteString("  ")
	r.WriteString("  ")
	x := 2
	if lo > 0 {
		b.WriteString(t.muted.Render(t.G.ellipsis) + gap)
		r.WriteString(t.muted.Render(strings.Repeat(t.G.tabOff, ell+len(gap))))
		x += ell + len(gap)
	}
	for i := lo; i < hi; i++ {
		lw := lipgloss.Width(secs[i])
		if i == cur {
			b.WriteString(t.bold.Render(secs[i]))
			r.WriteString(t.accent.Render(strings.Repeat(t.G.tabOn, lw)))
		} else {
			b.WriteString(secs[i])
			r.WriteString(t.muted.Render(strings.Repeat(t.G.tabOff, lw)))
		}
		spans[i] = [2]int{x, lw}
		b.WriteString(gap)
		r.WriteString(t.muted.Render(strings.Repeat(t.G.tabOff, len(gap))))
		x += lw + len(gap)
	}
	if hi < len(secs) {
		b.WriteString(t.muted.Render(t.G.ellipsis))
	}
	if rest := w - 2 - x; rest > 0 {
		r.WriteString(t.muted.Render(strings.Repeat(t.G.tabOff, rest)))
	}
	return fit(b.String(), w), fit(r.String(), w), spans
}

// settingsCols is where the value column goes in a body w cells wide.
func (s settingsScreen) settingsCols(w int) (nameW, valX, valW int) {
	for _, e := range s.entries {
		nameW = max(nameW, lipgloss.Width(settingLabel(e.Key)))
	}
	nameW = min(nameW, settingsNameMax)
	valX = 2 + nameW + 2
	return nameW, valX, max(w-valX-2-settingsSrcW-1, 6)
}

// drawLine draws one body line w cells wide.
func (m Model) drawLine(l setLine, w int) string {
	t, s := m.theme, m.set
	e := s.entries[l.entry]
	nameW, _, valW := s.settingsCols(w)
	switch l.kind {
	case lineHelp:
		if l.entry != s.sel {
			return "    " + t.muted.Render(truncate(e.Help, max(w-4, 0), t.G.ellipsis))
		}
		if parts := wrapNote(settingNote(e, m.o.Prog), w-4); l.part < len(parts) {
			return "    " + t.muted.Render(parts[l.part])
		}
		return ""
	case lineErr:
		return "    " + t.bad.Render(truncate(s.err, max(w-4, 0), t.G.ellipsis))
	case lineValue:
		name := fit(truncate(settingLabel(e.Key), nameW, t.G.ellipsis), nameW)
		head := "  " + name
		if l.entry == s.sel {
			head = t.accent.Bold(true).Render(t.G.sel + " " + name)
		}
		var v string
		switch val := (ipc.ConfigEntry{Value: textutil.MaskSetting(e.Key, e.Value)}).Text(); {
		case l.entry == s.sel && s.editing:
			v = fit(s.edit.View(), valW)
		case val == "":
			v = t.muted.Render(fit(textNotSet, valW))
		default:
			v = fit(truncate(val, valW, t.G.ellipsis), valW)
		}
		src := e.Source
		if !e.Live {
			src += " " + textRestartTag
		}
		return head + "  " + v + "  " + t.muted.Render(src)
	}
	return ""
}

// settingsBodyH is how many body lines show: the screen less the tabs,
// the box and the two footer lines.
func settingsBodyH(h int) int { return max(h-settingsTop-4, 1) }

// fitSettings scrolls the selected setting into view and sizes the field.
func (m *Model) fitSettings() {
	if !m.set.open || m.set.br.on || m.set.desk.on {
		return
	}
	w, h := m.size()
	if _, _, valW := m.set.settingsCols(w - 2); m.set.editing && m.set.editW != valW {
		m.set.editW = valW
		m.set.edit.SetWidth(valW)
	}
	lines, spans, _ := m.set.settingsLines(w-2, m.o.Prog)
	if m.set.sel >= len(spans) {
		return
	}
	bh, sp := settingsBodyH(h), spans[m.set.sel]
	top := min(m.set.top, sp[0])
	if sp[1] > top+bh {
		top = sp[1] - bh
	}
	m.set.top = max(min(top, len(lines)-bh), 0)
}

// settingsLayers draws the screen and its hit-test layers.
func (m Model) settingsLayers() []*lipgloss.Layer {
	w, h := m.size()
	t, s := m.theme, m.set
	switch {
	case s.br.on:
		return m.browsersLayers()
	case s.desk.on:
		return m.desktopLayers()
	}
	lines, spans, rows := s.settingsLines(w-2, m.o.Prog)
	_, valX, valW := s.settingsCols(w - 2)
	end := min(s.top+settingsBodyH(h), len(lines))
	top := min(s.top, end)
	var layers []*lipgloss.Layer
	hitBox := func(id string, x, y, w, z int) {
		layers = append(layers, lipgloss.NewLayer(blank(w, 1)).ID(id).X(x).Y(y).Z(z))
	}
	tabs, rule, tabSpans := m.settingsTabs(w)
	for i, sp := range tabSpans {
		if sp[1] > 0 {
			hitBox(layerTab+strconv.Itoa(i), sp[0], 0, sp[1], zRow)
		}
	}
	body := make([]string, 0, end-top)
	for i, l := range lines[top:end] {
		body = append(body, m.drawLine(l, w-2))
		key, y := s.entries[l.entry].Key, settingsTop+1+i
		switch {
		case top+i == rows[l.entry]:
			hitBox(layerSetVal+key, 1+valX, y, valW, zModal)
			fallthrough
		case top+i < spans[l.entry][1] && top+i > rows[l.entry]:
			hitBox(layerSet+key, 1, y, w-2, zRow)
		}
	}
	keys := textSettingsKeys
	if tk := strings.TrimSpace(m.tabKey(actPrevTab) + " " + m.tabKey(actNextTab)); tk != "" {
		keys = fmt.Sprintf(fmtSettingsTabKeys, tk) + keys
	}
	if s.editing {
		keys = textSettingsEditKeys
	}
	note := t.muted.Render(fmt.Sprintf(fmtSettingsKeysNote, m.o.Prog))
	if m.toast.text != "" {
		note, _, _ = m.toastView()
	}
	screen := strings.Join([]string{
		tabs, rule,
		pane(t, titleSettings, strings.Join(body, "\n"), w, h-settingsTop-2, true),
		fit(" "+t.muted.Render(keys), w),
		fit(" "+note, w),
	}, "\n")
	return append(layers, lipgloss.NewLayer(screen).Z(zDrawn))
}

// settingsClick selects the row under the pointer; on its value it also
// changes it, as enter does. A click on a tab shows its section.
func (m Model) settingsClick(kind, id string) (Model, tea.Cmd) {
	if i, err := strconv.Atoi(id); kind == "tab" && err == nil {
		m.set.editing, m.set.editW = false, 0
		m.set.err, m.set.errKey = "", ""
		m.set.showTab(i)
		m.fitSettings()
		return m, m.readTab()
	}
	if kind == "desk" {
		if i := slices.IndexFunc(m.set.desk.rows, func(r desktop.Status) bool { return string(r.Part) == id }); i >= 0 {
			if i != m.set.desk.sel { // it writes files outside our folders, so a second click does that
				m.set.desk.sel = i
				return m, nil
			}
			return m.toggleDesktop()
		}
		return m, nil
	}
	if kind == "br" {
		if i := slices.IndexFunc(m.set.br.rows, func(r browser.Status) bool { return r.ID == id }); i >= 0 {
			if i != m.set.br.sel { // it writes into a browser's folders, so a second click does that
				m.set.br.sel = i
				return m, nil
			}
			return m.toggleBrowser()
		}
		return m, nil
	}
	i := slices.IndexFunc(m.set.entries, func(e ipc.ConfigEntry) bool { return e.Key == id })
	if i < 0 || (kind != "set" && kind != "setv") {
		return m, nil
	}
	if m.set.editing && i == m.set.sel {
		return m, nil
	}
	m.set.sel, m.set.editing, m.set.editW = i, false, 0
	if kind == "set" {
		m.fitSettings()
		return m, nil
	}
	var cmd tea.Cmd
	m.set, cmd = m.set.change(m.d, 1)
	m.fitSettings()
	return m, m.cmd(cmd)
}
