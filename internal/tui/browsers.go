package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// BrowserSetup connects browsers to lazyaria. The TUI shows what it
// reports and never reads the browsers' files itself.
type BrowserSetup interface {
	Status() []browser.Status
	Install(ctx context.Context, ids ...string) ([]browser.Status, error)
	Uninstall(ids ...string) ([]browser.Status, error)
}

// layerBr is the hit-test id of a row of the Browsers tab.
const layerBr = "br:"

// browsersTimeout bounds one connect: it may fetch the extension file.
const browsersTimeout = time.Minute

// browsersTab is the settings screen's last tab. Its rows are the
// detected browsers, not settings, so it keeps its own selection.
type browsersTab struct {
	offered bool // Options.Browsers is set: the tab exists
	on      bool // the tab is the one shown
	rows    []browser.Status
	sel     int
}

type (
	// brStatusMsg is the browsers' state, read when the tab opens.
	brStatusMsg struct{ rows []browser.Status }
	// brDoneMsg is how a connect or disconnect went, with the state after it.
	brDoneMsg struct {
		rows []browser.Status
		text string
		bad  bool
	}
)

// stateWords says a state in the words the tab shows.
func stateWords(s browser.Status) string {
	w := map[browser.State]string{
		browser.Connected: stateConnected, browser.Restart: stateRestart, browser.Disabled: stateDisabled,
		browser.Removed: stateRemoved, browser.NotConnected: stateNotConnected, browser.AddonPending: statePending,
		browser.Broken: stateBroken, browser.Unsupported: stateUnsupported,
	}[s.State]
	if w == "" {
		w = string(s.State)
	}
	if !s.Tested {
		w += " " + textBrowserUntested
	}
	return w
}

// detailOf is the reason a status gives, without the untested mark the
// row already shows, or "" when it only repeats the state.
func detailOf(s browser.Status) string {
	d := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s.Detail), textBrowserUntested))
	if d == "" || d == stateWords(browser.Status{State: s.State, Tested: true}) || d == stateNotConnected || d == stateConnected {
		return ""
	}
	return d
}

// supportedBrowsers lists the supported browsers in words.
func supportedBrowsers() string {
	var names []string
	for _, b := range browser.Known {
		names = append(names, b.Name)
	}
	return fmt.Sprintf(fmtNameList, strings.Join(names[:len(names)-1], ", "), names[len(names)-1])
}

// canToggle says whether enter does anything on a row.
func canToggle(s browser.Status) bool {
	return s.State != browser.Unsupported // every other state has our files to remove
}

func (m Model) readBrowsers() tea.Cmd {
	b := m.o.Browsers
	if b == nil {
		return nil
	}
	return m.cmd(func() tea.Msg { return brStatusMsg{b.Status()} })
}

// toggleBrowser connects a browser that is not, or disconnects one that is.
func (m Model) toggleBrowser() (Model, tea.Cmd) {
	t := &m.set.br
	if m.o.Browsers == nil || m.brBusy || t.sel >= len(t.rows) {
		return m, nil
	}
	s := t.rows[t.sel]
	if !canToggle(s) {
		return m, nil
	}
	m.brBusy = true
	b, install := m.o.Browsers, s.State == browser.NotConnected || s.State == browser.Broken
	return m, m.cmd(func() tea.Msg {
		var (
			rows []browser.Status
			err  error
		)
		if install {
			ctx, cancel := context.WithTimeout(context.Background(), browsersTimeout)
			defer cancel()
			rows, err = b.Install(ctx, s.ID)
		} else {
			rows, err = b.Uninstall(s.ID)
		}
		done := brDoneMsg{rows: b.Status()} // what is on disk now, whatever the call said
		i := slices.IndexFunc(rows, func(r browser.Status) bool { return r.ID == s.ID })
		switch {
		case err != nil:
			done.text, done.bad = err.Error(), true
		case i < 0:
		case !install:
			done.text = fmt.Sprintf(fmtBrowserOff, s.Name)
		default:
			done.text, done.bad = installNote(rows[i])
		}
		return done
	})
}

func (m Model) gotBrowsers(rows []browser.Status) Model {
	t := &m.set.br
	var id string
	if t.sel < len(t.rows) {
		id = t.rows[t.sel].ID
	}
	t.rows = rows
	if i := slices.IndexFunc(rows, func(r browser.Status) bool { return r.ID == id }); i >= 0 {
		t.sel = i
	}
	t.sel = min(t.sel, max(len(rows)-1, 0))
	return m
}

func (m Model) browsersDone(msg brDoneMsg) (Model, tea.Cmd) {
	m = m.gotBrowsers(msg.rows)
	m.brBusy = false
	if msg.text == "" {
		return m, nil
	}
	return m, m.showToast(toast{text: msg.text, bad: msg.bad})
}

// browsersInput handles a key on the Browsers tab.
func (m Model) browsersInput(k tea.KeyPressMsg, act string) (Model, tea.Cmd) {
	return m.rowsInput(k, act, len(m.set.br.rows), Model.toggleBrowser)
}

// rowsInput handles a key on a tab of n rows to turn on or off, the
// Browsers or the Desktop tab. The keys are the settings screen's own,
// so a rebinding cannot take them.
func (m Model) rowsInput(k tea.KeyPressMsg, act string, n int, toggle func(Model) (Model, tea.Cmd)) (Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.set = settingsScreen{}
	case "down", "j":
		m.set.move(1)
	case "up", "k":
		m.set.move(-1)
	case "pgdown", "ctrl+d":
		m.set.move(settingsPage)
	case "pgup", "ctrl+u":
		m.set.move(-settingsPage)
	case "home", "g":
		m.set.move(-n)
	case "end", "G":
		m.set.move(n)
	case "enter", "space":
		return toggle(m)
	default:
		switch act {
		case actNextTab:
			m.set.switchTab(1)
		case actPrevTab:
			m.set.switchTab(-1)
		default:
			return m, nil
		}
		m.fitSettings()
		return m, m.readTab()
	}
	return m, nil
}

// browsersBody lays out the tab's body for w by h cells: a line per
// browser, and under the selected one its reason and fix. start is the
// line each row begins at.
func (m Model) browsersBody(w, h int) (lines []string, rowAt []int, first int) {
	t, br := m.theme, m.set.br
	if len(br.rows) == 0 {
		return []string{"  " + t.muted.Render(truncate(fmt.Sprintf(fmtNoBrowsers, supportedBrowsers()), max(w-4, 1), t.G.ellipsis))}, nil, 0
	}
	nameW := 0
	for _, r := range br.rows {
		nameW = max(nameW, lipgloss.Width(r.Name))
	}
	nameW = min(nameW, 20)
	rowAt = make([]int, len(br.rows))
	blockEnd := 0
	for i, r := range br.rows {
		rowAt[i] = len(lines)
		name := fit(truncate(r.Name, nameW, t.G.ellipsis), nameW)
		state := truncate(stateWords(r), max(w-nameW-6, 0), t.G.ellipsis)
		head := "  " + name + "  "
		if i == br.sel {
			head = t.accent.Bold(true).Render(t.G.sel+" "+name) + "  "
		}
		style := lipgloss.NewStyle()
		switch r.State {
		case browser.Connected:
			style = t.accent
		case browser.Broken:
			style = t.bad
		}
		lines = append(lines, head+style.Render(state))
		if i != br.sel {
			continue
		}
		for _, s := range []string{detailOf(r), r.Fix} {
			for _, l := range strings.Split(ansi.Wordwrap(s, max(w-6, 1), ""), "\n") {
				if l != "" {
					lines = append(lines, "    "+t.muted.Render(l))
				}
			}
		}
		if !canToggle(r) && r.Fix == "" && detailOf(r) == "" {
			lines = append(lines, "    "+t.muted.Render(textBrowserNotNeeded))
		}
		blockEnd = len(lines)
	}
	// Scroll so the selected browser and as much of its text as fits show.
	first = max(min(rowAt[br.sel], blockEnd-h), 0)
	return lines, rowAt, first
}

// browsersLayers draws the settings screen with the Browsers tab shown.
func (m Model) browsersLayers() []*lipgloss.Layer {
	w, h := m.size()
	lines, rowAt, first := m.browsersBody(w-2, settingsBodyH(h))
	ids := make([]string, len(m.set.br.rows))
	for i, r := range m.set.br.rows {
		ids[i] = r.ID
	}
	busy := ""
	if m.brBusy {
		busy = textBrowsersBusy
	}
	return m.rowsScreen(lines, rowAt, first, layerBr, ids, textBrowsersKeys, busy)
}

// rowsScreen draws the settings screen around a tab of rows to turn on
// or off: the tabs, the body's lines from first, a hit box per row
// shown (layer + ids[i]), the keys line, and the busy note or toast.
func (m Model) rowsScreen(lines []string, rowAt []int, first int, layer string, ids []string, keys, busy string) []*lipgloss.Layer {
	w, h := m.size()
	t := m.theme
	end := min(first+settingsBodyH(h), len(lines))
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
	for i, at := range rowAt {
		if at >= first && at < end {
			hitBox(layer+ids[i], 1, settingsTop+1+at-first, w-2, zRow)
		}
	}
	if tk := strings.TrimSpace(m.tabKey(actPrevTab) + " " + m.tabKey(actNextTab)); tk != "" {
		keys = fmt.Sprintf(fmtSettingsTabKeys, tk) + keys
	}
	note := ""
	if busy != "" {
		note = t.muted.Render(busy)
	}
	if m.toast.text != "" {
		note, _, _ = m.toastView()
	}
	screen := strings.Join([]string{
		tabs, rule,
		pane(t, titleSettings, strings.Join(lines[first:end], "\n"), w, h-settingsTop-2, true),
		fit(" "+t.muted.Render(keys), w),
		fit(" "+note, w),
	}, "\n")
	return append(layers, lipgloss.NewLayer(screen).Z(zDrawn))
}

// installNote says how connecting one browser went: restart it, or why
// it is not done yet.
func installNote(s browser.Status) (text string, bad bool) {
	switch s.State {
	case browser.Connected, browser.Restart:
		return fmt.Sprintf(fmtBrowserRestart, s.Name), false
	}
	if text = detailOf(s); text == "" {
		text = stateWords(s)
	}
	return text, s.State == browser.Broken
}

// browsersToConnect are the detected browsers that are worth offering a
// connect: not connected, or broken, and able to finish.
func browsersToConnect(b BrowserSetup) []browser.Status {
	if b == nil {
		return nil
	}
	return slices.DeleteFunc(b.Status(), func(s browser.Status) bool { return !s.Offer })
}

func browserNames(rows []browser.Status) string {
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name
	}
	return strings.Join(names, ", ")
}

// connectBrowsers connects rows and says how it went, in one line.
func connectBrowsers(b BrowserSetup, rows []browser.Status) (text string, bad bool) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	ctx, cancel := context.WithTimeout(context.Background(), browsersTimeout)
	defer cancel()
	after, err := b.Install(ctx, ids...)
	if err != nil {
		return err.Error(), true
	}
	var restart, other []string
	for _, s := range after {
		if t, isBad := installNote(s); s.State == browser.Connected || s.State == browser.Restart {
			restart = append(restart, s.Name)
		} else {
			other, bad = append(other, s.Name+": "+t), bad || isBad
		}
	}
	if len(restart) > 0 {
		other = append([]string{fmt.Sprintf(fmtBrowserRestart, strings.Join(restart, ", "))}, other...)
	}
	return strings.Join(other, "; "), bad
}
