package tui

import tea "charm.land/bubbletea/v2"

const tabFinishedIx = 2

// limit is how many jobs the snapshot asks for: history.list_limit, and
// a page more for each load past it.
func (m Model) limit() int { return max(m.histLimit, m.o.Settings.History.ListLimit) }

// loadMore asks for the next page of finished downloads once the cursor
// comes within a screen of the end of the Finished tab and the daemon
// has more there than is loaded. The daemon puts finished jobs last, so
// a larger limit returns the same rows plus the next page.
// shortcut: every event re-fetches all loaded pages; switch to offset pages if the benchmark shows the cost
func (m *Model) loadMore() tea.Cmd {
	// a snapshot short of the limit already holds every job
	if m.loadingMore || m.d == nil || m.tab != tabFinishedIx || m.filter.filtering() || len(m.jobs) < m.limit() {
		return nil
	}
	rows := m.rows()
	if len(rows) >= m.tabCount(m.tab) || m.cursor() < len(rows)-m.layout().visibleRows() {
		return nil
	}
	m.histLimit = m.limit() + m.o.Settings.History.ListLimit
	m.loadingMore = true
	return m.refetch()
}
