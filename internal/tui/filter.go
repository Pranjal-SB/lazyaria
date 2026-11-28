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
	pinned      string       // the one job shown instead of a search, by id
	head        string       // the pinned job's title
	results     []*store.Job // in the daemon's order
	gen         int          // bumped on every edit, so older replies are dropped
	sent, shown int          // searches asked, and the newest one whose reply is shown
}

type (
	filterTickMsg struct{ gen int }
	pinMsg        struct {
		conn int
		num  int64
		jobs []*store.Job
		err  error
	}
	searchMsg struct {
		conn, gen int // the connection and filter generations it was asked in
		req       int // which search of this filter it answers
		query     string
		jobs      []*store.Job
		err       error
	}
)

// Tab actions leave the results for the tabs.
var tabActions = []string{actTab1, actTab2, actTab3, actTab4, actNextTab, actPrevTab}

// jobActions act on the selected job; they wait while the rows shown
// are not yet the results for what was typed. New job keys belong here.
var jobActions = []string{actToggle, actRemove}

// stale says the field holds a query whose results are not in yet, so
// the rows shown belong to the tab or to an older query.
func (f filter) stale() bool {
	return f.on && f.pinned == "" && strings.TrimSpace(f.field.Value()) != f.query
}

// filtering says the list shows results instead of a tab.
func (f filter) filtering() bool { return f.on && (f.query != "" || f.pinned != "") }

// slot is the selection slot of what the list shows.
func (m Model) slot() int {
	if m.filter.filtering() {
		return resultsSlot
	}
	return m.tab
}

func (m Model) openFilter() (Model, tea.Cmd) {
	if !m.filter.on || m.filter.pinned != "" { // a pinned view has no field
		m.filter = filter{on: true, field: form.NewField("", "", placeFilter, m.theme.muted), gen: m.filter.gen + 1}
		m.sel[resultsSlot], m.selIx[resultsSlot], m.top[resultsSlot] = "", 0, 0
	}
	m.selWant = "" // a late job to select would close the field under the typing
	m.filter.focused = true
	m.filter.field.SetWidth(m.filterFieldWidth())
	m.filter.field.Focus()
	return m, nil
}

// filterFieldWidth is the field's text width: the line less the indent,
// the prompt and the cursor.
func (m Model) filterFieldWidth() int { return max(m.layout().w-6, 1) }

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
		if m.filter.stale() { // no need to wait out the typing pause
			cmd := m.searchCmd()
			return m, cmd
		}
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

// searchCmd asks the daemon for the field's matches, or for the pinned job.
// shortcut: shows the first history.list_limit matches; add offset paging if someone needs more
func (m *Model) searchCmd() tea.Cmd {
	q, pinned := strings.TrimSpace(m.filter.field.Value()), m.filter.pinned
	if !m.filter.on || q == "" && pinned == "" || m.d == nil {
		return nil
	}
	m.filter.sent++
	d, conn, gen, req, limit := m.d, m.gen, m.filter.gen, m.filter.sent, m.o.Settings.History.ListLimit
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		if pinned != "" {
			snap, err := d.List(ctx, true, 1, pinned)
			return searchMsg{conn, gen, req, "", snap.Jobs, err}
		}
		js, err := d.Search(ctx, q, limit, 0)
		return searchMsg{conn, gen, req, q, js, err}
	})
}

// pinCmd fetches one job that is not among the loaded rows, to show it alone.
func (m Model) pinCmd(id string, num int64) tea.Cmd {
	d, conn := m.d, m.gen
	if d == nil {
		return nil
	}
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		snap, err := d.List(ctx, true, 1, id)
		return pinMsg{conn, num, snap.Jobs, err}
	})
}

// gotPin shows the job alone, with esc to go back, or says it is gone.
func (m Model) gotPin(msg pinMsg) (Model, tea.Cmd) {
	switch {
	case msg.conn != m.gen:
		return m, nil
	case msg.err != nil:
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	case len(msg.jobs) == 0:
		return m, m.showToast(toast{text: fmt.Sprintf(fmtGone, msg.num)})
	}
	j := msg.jobs[0]
	m.closeFilter()
	m.filter.on, m.filter.pinned, m.filter.results = true, j.ID, msg.jobs[:1]
	m.filter.head = fmt.Sprintf(fmtPinnedHead, j.Num, j.Name)
	m.sel[resultsSlot], m.selIx[resultsSlot], m.top[resultsSlot] = j.ID, 0, 0
	return m, nil
}

// gotSearch shows a reply for the field as it is now.
func (m Model) gotSearch(msg searchMsg) (Model, tea.Cmd) {
	if msg.conn != m.gen || msg.gen != m.filter.gen || !m.filter.on || msg.req <= m.filter.shown {
		return m, nil
	}
	m.filter.shown = msg.req
	if msg.err != nil {
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	}
	if m.filter.pinned != "" && len(msg.jobs) == 0 && len(m.filter.results) > 0 {
		num := m.filter.results[0].Num
		m.closeFilter()
		return m, m.showToast(toast{text: fmt.Sprintf(fmtGone, num)})
	}
	m.filter.results = msg.jobs
	if m.filter.pinned == "" {
		m.filter.query = msg.query
	}
	return m, nil
}

// filterLine is the field and a plain rule, in place of the tabs.
func (m Model) filterLine(w int) (line, rule string) {
	t := m.theme
	rule = "  " + t.muted.Render(strings.Repeat(t.G.tabOff, max(w-2, 0)))
	if m.filter.pinned != "" {
		return fit("  "+keyLine(t, fmtPinnedBack, emptyFilterKey), w), rule
	}
	prompt := t.muted.Render(textFilterPrompt)
	if m.filter.focused {
		prompt = t.accent.Bold(true).Render(textFilterPrompt)
	}
	return fit("  "+prompt+" "+m.filter.field.View(), w), rule
}

// listTitle is the list pane's title: the tab, or what the results are.
func (m Model) listTitle() string {
	if m.filter.pinned != "" {
		return m.filter.head
	}
	if m.filter.filtering() {
		return fmt.Sprintf(fmtResults, m.filter.query, len(m.filter.results))
	}
	if m.loadingMore && m.tab == tabFinishedIx {
		return fmt.Sprintf(fmtLoadingTitle, tabs[m.tab].name, textLoadingMore)
	}
	return tabs[m.tab].name
}
