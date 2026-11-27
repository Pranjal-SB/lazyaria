package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

const filterDebounce = 150 * time.Millisecond

// resultsSlot is the selection and scroll slot of the results list,
// after the tabs' own.
const resultsSlot = len(tabs)

// filter is the search over the whole history that `/` opens in place
// of the tabs. The daemon does the matching; the TUI only shows results.
type filter struct {
	on, focused bool
	field       form.Field
	query       string       // what results are for; "" shows the tabs
	results     []*store.Job // in the daemon's order
	gen         int          // bumped on every edit, so older replies are dropped
}

type (
	filterTickMsg struct{ gen int }
	searchMsg     struct {
		conn, gen int // the connection and filter generations it was asked in
		query     string
		jobs      []*store.Job
		err       error
	}
)

// Tab actions leave the results for the tabs.
var tabActions = []string{actTab1, actTab2, actTab3, actTab4, actNextTab, actPrevTab}

// filtering says the list shows results instead of a tab.
func (f filter) filtering() bool { return f.on && f.query != "" }

// slot is the selection slot of what the list shows.
func (m Model) slot() int {
	if m.filter.filtering() {
		return resultsSlot
	}
	return m.tab
}

func (m Model) openFilter() (Model, tea.Cmd) {
	if !m.filter.on {
		m.filter = filter{on: true, field: form.NewField("", "", placeFilter, m.theme.muted), gen: m.filter.gen + 1}
		m.sel[resultsSlot], m.selIx[resultsSlot], m.top[resultsSlot] = "", 0, 0
	}
	m.filter.focused = true
	m.filter.field.SetWidth(max(m.layout().w-6, 1))
	m.filter.field.Focus()
	return m, nil
}

func (m *Model) closeFilter() { m.filter = filter{gen: m.filter.gen + 1} }

// filterKey handles a key while the field has focus: enter goes to the
// list, esc closes, everything else edits.
func (m Model) filterKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.closeFilter()
		return m, nil
	case "enter":
		if strings.TrimSpace(m.filter.field.Value()) == "" {
			m.closeFilter()
			return m, nil
		}
		m.filter.focused = false
		m.filter.field.Blur()
		return m, nil
	}
	return m.filterInput(k)
}

// filterInput edits the field with a key or a paste, then searches once
// typing pauses. An empty field shows the tabs again.
func (m Model) filterInput(msg tea.Msg) (Model, tea.Cmd) {
	before := m.filter.field.Value()
	var cmd tea.Cmd
	m.filter.field, cmd = m.filter.field.Update(msg)
	if m.filter.field.Value() == before {
		return m, cmd
	}
	m.filter.gen++
	if strings.TrimSpace(m.filter.field.Value()) == "" {
		m.filter.query, m.filter.results = "", nil
		return m, cmd
	}
	gen := m.filter.gen
	return m, tea.Batch(cmd, tea.Tick(filterDebounce, func(time.Time) tea.Msg { return filterTickMsg{gen} }))
}

// searchCmd asks the daemon for the field's matches.
// shortcut: shows the first history.list_limit matches; add offset paging if someone needs more
func (m Model) searchCmd() tea.Cmd {
	q := strings.TrimSpace(m.filter.field.Value())
	if !m.filter.on || q == "" || m.d == nil {
		return nil
	}
	d, conn, gen, limit := m.d, m.gen, m.filter.gen, m.o.Settings.History.ListLimit
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		js, err := d.Search(ctx, q, limit, 0)
		return searchMsg{conn, gen, q, js, err}
	})
}

// gotSearch shows a reply for the field as it is now.
func (m Model) gotSearch(msg searchMsg) (Model, tea.Cmd) {
	if msg.conn != m.gen || msg.gen != m.filter.gen || !m.filter.on {
		return m, nil
	}
	if msg.err != nil {
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	}
	m.filter.query, m.filter.results = msg.query, msg.jobs
	return m, nil
}

// filterLine is the field and a plain rule, in place of the tabs.
func (m Model) filterLine(w int) (line, rule string) {
	t := m.theme
	prompt := t.muted.Render(textFilterPrompt)
	if m.filter.focused {
		prompt = t.accent.Bold(true).Render(textFilterPrompt)
	}
	return fit("  "+prompt+" "+m.filter.field.View(), w), "  " + t.muted.Render(strings.Repeat(t.G.tabOff, max(w-2, 0)))
}

// listTitle is the list pane's title: the tab, or what the results are.
func (m Model) listTitle() string {
	if m.filter.filtering() {
		return fmt.Sprintf(fmtResults, m.filter.query, len(m.filter.results))
	}
	return tabs[m.tab].name
}
