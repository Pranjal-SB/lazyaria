package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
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
	settingsSrcW    = 23 // "override (not used yet)"
)

// What a body line of the settings screen holds.
const (
	lineBlank = iota
	lineHead  // a section's name
	lineValue // a setting's name, value and source
	lineHelp
	lineErr
)

type setLine struct{ entry, kind int }

// settingsLines lays out the body: a heading per section, then two lines
// per setting, three with an error under it. spans[i] is where setting
// i's lines start (its heading, if first in a section) and end; rows[i]
// is its value line. Only the lines shown get drawn.
func (s settingsScreen) settingsLines() (lines []setLine, spans [][2]int, rows []int) {
	section := ""
	for i, e := range s.entries {
		start := len(lines)
		if sec := settingSection(e.Key); sec != section {
			if section != "" {
				lines = append(lines, setLine{i, lineBlank})
				start++
			}
			section = sec
			lines = append(lines, setLine{i, lineHead})
		}
		rows = append(rows, len(lines))
		lines = append(lines, setLine{i, lineValue}, setLine{i, lineHelp})
		if s.err != "" && s.errKey == e.Key {
			lines = append(lines, setLine{i, lineErr})
		}
		spans = append(spans, [2]int{start, len(lines)})
	}
	return lines, spans, rows
}

func settingSection(key string) string { s, _, _ := strings.Cut(key, "."); return s }

func settingName(key string) string { _, n, _ := strings.Cut(key, "."); return n }

// settingsCols is where the value column goes in a body w cells wide.
func (s settingsScreen) settingsCols(w int) (nameW, valX, valW int) {
	for _, e := range s.entries {
		nameW = max(nameW, lipgloss.Width(settingName(e.Key)))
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
	case lineHead:
		return " " + t.bold.Render(settingSection(e.Key))
	case lineHelp:
		help := e.Help
		if !e.Live {
			help = textRestartMark + ". " + help
		}
		return "    " + t.muted.Render(truncate(help, max(w-4, 0), t.G.ellipsis))
	case lineErr:
		return "    " + t.bad.Render(truncate(s.err, max(w-4, 0), t.G.ellipsis))
	case lineValue:
		name := fit(truncate(settingName(e.Key), nameW, t.G.ellipsis), nameW)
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
		if config.Unused(e.Key) {
			src += " " + textNotUsedYet
		}
		return head + "  " + v + "  " + t.muted.Render(src)
	}
	return ""
}

// settingsBodyH is how many body lines show: the screen less the box and
// the two footer lines.
func settingsBodyH(h int) int { return max(h-4, 1) }

// fitSettings scrolls the selected setting into view and sizes the field.
func (m *Model) fitSettings() {
	if !m.set.open {
		return
	}
	w, h := m.size()
	if _, _, valW := m.set.settingsCols(w - 2); m.set.editing && m.set.editW != valW {
		m.set.editW = valW
		m.set.edit.SetWidth(valW)
	}
	lines, spans, _ := m.set.settingsLines()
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
	lines, spans, rows := s.settingsLines()
	_, valX, valW := s.settingsCols(w - 2)
	end := min(s.top+settingsBodyH(h), len(lines))
	top := min(s.top, end)
	var layers []*lipgloss.Layer
	hitBox := func(id string, x, y, w, z int) {
		layers = append(layers, lipgloss.NewLayer(blank(w, 1)).ID(id).X(x).Y(y).Z(z))
	}
	body := make([]string, 0, end-top)
	for i, l := range lines[top:end] {
		body = append(body, m.drawLine(l, w-2))
		key := s.entries[l.entry].Key
		switch {
		case top+i == rows[l.entry]:
			hitBox(layerSetVal+key, 1+valX, 1+i, valW, zModal)
			fallthrough
		case top+i < spans[l.entry][1] && top+i > rows[l.entry]:
			hitBox(layerSet+key, 1, 1+i, w-2, zRow)
		}
	}
	keys := textSettingsKeys
	if s.editing {
		keys = textSettingsEditKeys
	}
	note := t.muted.Render(fmt.Sprintf(fmtSettingsKeysNote, m.o.Prog))
	if m.toast.text != "" {
		note, _, _ = m.toastView()
	}
	screen := strings.Join([]string{
		pane(t, titleSettings, strings.Join(body, "\n"), w, h-2, true),
		fit(" "+t.muted.Render(keys), w),
		fit(" "+note, w),
	}, "\n")
	return append(layers, lipgloss.NewLayer(screen).Z(zDrawn))
}

// settingsClick selects the row under the pointer; on its value it also
// changes it, as enter does.
func (m Model) settingsClick(kind, id string) (Model, tea.Cmd) {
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
