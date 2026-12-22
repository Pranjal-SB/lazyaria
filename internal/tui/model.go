// Package tui is the terminal interface: a thin client of the daemon. It
// formats and lays out what the daemon sends and never derives download
// facts itself. Every daemon call runs in a tea.Cmd.
package tui

import (
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// Model is the whole TUI state.
type Model struct {
	o           Options
	theme       Theme
	keys        []keyDef // the key table with the [keys] bindings
	keyProblems []string // what is wrong with those bindings

	gen      int // connection generation; bumped on every disconnect
	d        Daemon
	ev       <-chan daemon.Event
	fr       <-chan daemon.Frame
	everUp   bool
	failures int  // connects failed in a row
	stopped  bool // the daemon said it was stopping: no reconnect until a key
	lastErr  error
	backoff  time.Duration
	pending  bool // a debounced re-fetch is scheduled

	histLimit   int  // the snapshot limit once paging grew it; 0 before
	loadingMore bool // a larger snapshot is on its way

	jobs    []*store.Job
	seq     uint64 // the applied snapshot's bus sequence
	summary daemon.Summary
	status  ipc.Status
	speeds  []int64 // download speed samples for the sparkline, oldest first

	w, h        int
	tab         int
	sel         [len(tabs) + 1]string // the selected job's id, per tab, then for the filter's results
	selIx       [len(tabs) + 1]int    // its row, kept when the job leaves the tab
	top         [len(tabs) + 1]int    // the first row shown, per tab and for results
	showDetails bool                  // narrow layouts: the pane under the list is open
	hover       string                // the layer under the pointer
	toast       toast                 // the note in the footer
	toastSeq    int
	remove      removeModal // the remove dialog, when open
	set         settingsScreen
	first       firstRun  // the first-run screen, when open
	brBusy      bool      // a browser connect or disconnect runs; it outlives the settings screen
	deskBusy    bool      // a desktop turn on or off runs; it outlives the settings screen
	firstShown  bool      // it opened once already this session
	reloadSeq   int       // the newest settings reload asked for
	listSeq     int       // the newest settings list asked for
	add         addForm   // the add form, when open
	prompt      prompt    // a small dialog such as the refresh link, when open
	promptSeq   int       // numbers prompts
	menu        menu      // the right-click menu, when open
	click1      lastClick // the last left click on a row, for double clicks
	selWant     string    // a job to select once the list has it
	addSeq      int       // numbers add batches, so a stale one is known
	selMoved    time.Time // when the daemon last moved the selection to another job
	help        bool      // the key help is open
	helpTop     int       // the first help line shown when it scrolls
	detTop      int       // the first details line shown
	detView     int       // the torrent view the pane shows: detInfo, detPeers or detTrackers
	dumb        bool      // TERM=dumb: ASCII glyphs, no links
	filter      filter    // the search that / opens
	upd         updateUI  // the update notice and What's new screen

	det      daemon.Details // the last details reply
	detID    string         // the job the pane shows; "" while it is hidden
	detSeq   int            // bumped when the job changes, so older ticks are dropped
	detAt    time.Time      // when the last fetch started
	detBusy  bool           // a fetch is running
	detAgain bool           // the job changed while it ran: fetch once more after
	detDue   bool           // a fetch is scheduled
	evSeq    uint64         // the sequence number of the last event taken in
}

func New(o Options) Model {
	m := Model{o: o}
	m.theme = m.newTheme()
	m.keys, m.keyProblems = keymap(o.Settings)
	return m
}

func (m Model) Init() tea.Cmd { return tea.Batch(m.connect(), m.keysToast()) }

func (m Model) cmd(c tea.Cmd) tea.Cmd { return guard(c, m.o.CrashDir) }

func (m Model) now() time.Time {
	if m.o.Now != nil {
		return m.o.Now()
	}
	return time.Now()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer logPanic(m.o.CrashDir)
	before := m.selectedID()
	m, cmd := m.update(msg)
	m.syncSel()
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg, pinMsg: // a pin answers the person's "Show it"
	default:
		if after := m.selectedID(); before != "" && after != before {
			m.selMoved = m.now()
		}
	}
	// Both change m, so they run before m is returned: Go leaves the order
	// of a plain operand and the calls in one return statement open.
	details := m.watchDetails(msg)
	var more tea.Cmd
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg: // only a move loads, so a failing load is not retried in a loop
		more = m.loadMore()
	}
	return m, tea.Batch(cmd, details, more)
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.add.setWidth(m.formFieldWidth())
		m.prompt.setWidth(m.formFieldWidth())
		if m.filter.on && m.filter.pinned == "" { // a pinned view has no field
			m.filter.field.SetWidth(m.filterFieldWidth())
		}
		m.fitSettings()
		if m.first.open {
			m.first.dir.SetWidth(m.firstFieldWidth())
		}
	case tea.PasteMsg:
		return m.paste(msg)
	case addMsg:
		return m.added(msg)
	case linksFileMsg:
		return m.linksFileLoaded(msg), nil
	case tea.EnvMsg:
		if msg.Getenv("TERM") == "dumb" {
			m.dumb = true
			m.theme = m.newTheme()
		}
	case selectJobMsg:
		m.selWant = msg.id
	case probeMsg:
		select {
		case msg.reply <- Probe{Seq: min(m.seq, m.evSeq), Screen: m.View().Content,
			Busy: m.pending || m.detDue || m.detBusy || m.detAgain || m.selWant != ""}:
		default:
		}
	case connectedMsg:
		if msg.gen != m.gen {
			return m, m.closeCmd(msg.d)
		}
		m.d, m.ev, m.fr, m.status = msg.d, msg.ev, msg.fr, msg.status
		m.everUp, m.failures, m.lastErr, m.backoff, m.stopped = true, 0, nil, 0, false
		m.detID = "" // fetch the details again from the new connection
		m.setSnapshot(msg.snap)
		m.speeds = nil
		for _, s := range msg.snap.Speed {
			m.addSpeed(s.Down)
		}
		search := m.searchCmd() // the results may have changed while away
		m, first := m.maybeFirstRun()
		return m, tea.Batch(m.waitEvent(), m.waitFrame(), search, first)
	case disconnectedMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		var cmds []tea.Cmd
		if m.d != nil {
			cmds = append(cmds, m.closeCmd(m.d))
		}
		m.gen++
		m.d, m.ev, m.fr, m.pending, m.loadingMore = nil, nil, nil, false, false
		m.detBusy, m.detAgain = false, false // a call on the old connection ends no call of the new one
		if m.stopped {
			return m, tea.Batch(cmds...)
		}
		m.failures++
		if msg.err != nil {
			m.lastErr = msg.err
		}
		m.backoff = nextBackoff(m.backoff)
		gen := m.gen
		cmds = append(cmds, tea.Tick(m.backoff, func(time.Time) tea.Msg { return retryMsg{gen} }))
		return m, tea.Batch(cmds...)
	case retryMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		return m, m.connect()
	case eventMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		m.evSeq = msg.ev.Seq
		if msg.ev.Type == daemon.EvStopping {
			m.stopped = true
		}
		if p, ok := msg.ev.Data["phase"].(string); ok && msg.ev.Type == "engine.state" {
			m.status.EngineState = p
		}
		m.updateEvent(msg.ev)
		cmds := []tea.Cmd{m.waitEvent()}
		if msg.ev.Type == daemon.EvConfigChanged {
			cmds = append(cmds, m.reload())
			if m.set.open {
				cmds = append(cmds, m.fetchSettings(false))
			}
		}
		if !m.pending {
			m.pending = true
			gen := m.gen
			cmds = append(cmds, tea.Tick(debounce, func(time.Time) tea.Msg { return debounceMsg{gen} }))
		}
		return m, tea.Batch(cmds...)
	case debounceMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		m.pending = false
		search := m.searchCmd()
		return m, tea.Batch(m.refetch(), search)
	case filterTickMsg:
		if msg.gen == m.filter.gen {
			search := m.searchCmd()
			return m, search
		}
	case searchMsg:
		return m.gotSearch(msg)
	case pinMsg:
		return m.gotPin(msg)
	case snapshotMsg:
		// Re-fetches can overlap: an older snapshot must not replace a
		// newer one, nor one asked with a smaller limit the loaded pages.
		if msg.gen != m.gen || msg.limit < m.limit() {
			return m, nil
		}
		m.loadingMore = false
		if msg.err != nil && msg.limit == m.histLimit {
			m.histLimit -= m.o.Settings.History.ListLimit // the page did not come; ask again on the next move
		}
		if msg.err == nil && msg.snap.Seq >= m.seq {
			m.setSnapshot(msg.snap)
		}
	case frameMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		m.patch(msg.f)
		if len(msg.f.Items) > 0 {
			m.addSpeed(msg.f.Summary.Down)
		}
		return m, m.waitFrame()
	case settingsMsg:
		return m.applySettings(msg)
	case keyProblemsMsg:
		return m, m.showToast(toast{text: msg.text, bad: true})
	case firstRunListMsg:
		return m.openFirstRun(msg), nil
	case firstRunMsg:
		return m.firstRunDone(msg)
	case configListMsg:
		return m.gotSettings(msg)
	case brStatusMsg:
		if m.set.open {
			m = m.gotBrowsers(msg.rows)
		}
	case brDoneMsg:
		return m.browsersDone(msg)
	case deskStatusMsg:
		if m.set.open {
			m = m.gotDesktop(msg.rows)
		}
	case deskDoneMsg:
		return m.desktopDone(msg)
	case settingDoneMsg:
		m.set = m.set.done(msg)
		m.fitSettings()
	case detailsMsg:
		m.gotDetails(msg)
	case notesMsg:
		m.gotNotes(msg)
	case doneMsg:
		return m.done(msg)
	case moveMsg:
		return m.moved(msg)
	case promptDoneMsg:
		return m.promptDone(msg)
	case globalLimitsMsg:
		return m.gotGlobalLimits(msg)
	case toastDoneMsg:
		if msg.seq == m.toast.seq {
			m.toast = toast{}
		}
	case tea.KeyPressMsg:
		if m.stopped && m.d == nil && m.actionFor(msg.String()) != actQuit && msg.String() != "ctrl+c" {
			m.stopped = false
			return m, m.connect()
		}
		return m.key(msg)
	case tea.MouseMsg:
		return m.mouse(msg)
	}
	return m, nil
}

// cursor is the selected row of the current tab, or -1 when it is empty.
// The selection follows its job when the daemon reorders the list; when
// the job leaves the tab the row number stays.
func (m Model) cursor() int {
	rows := m.rows()
	if len(rows) == 0 {
		return -1
	}
	if i := slices.IndexFunc(rows, func(j *store.Job) bool { return j.ID == m.sel[m.slot()] }); i >= 0 {
		return i
	}
	return min(m.selIx[m.slot()], len(rows)-1)
}

func (m Model) selectedID() string {
	if j := m.selected(); j != nil {
		return j.ID
	}
	return ""
}

func (m Model) selected() *store.Job {
	if i := m.cursor(); i >= 0 {
		return m.rows()[i]
	}
	return nil
}

// move selects the row delta rows away, stopping at the ends.
func (m *Model) move(delta int) {
	rows := m.rows()
	if i := m.cursor(); i >= 0 {
		i = min(max(i+delta, 0), len(rows)-1)
		m.sel[m.slot()], m.selIx[m.slot()] = rows[i].ID, i
	}
}

// syncSel keeps the tab, the selection and the scroll valid after any change.
func (m *Model) syncSel() {
	if i := slices.IndexFunc(m.jobs, func(j *store.Job) bool { return j.ID == m.selWant }); i >= 0 {
		if t := tabOf(m.jobs[i].State); t < m.tabsShown() {
			m.closeFilter() // the job is shown in its tab
			m.tab, m.sel[t] = t, m.selWant
		}
		m.selWant = ""
	}
	if m.tab >= m.tabsShown() {
		m.tab = 0
	}
	i := m.cursor()
	if i < 0 {
		m.top[m.slot()] = 0
		return
	}
	m.sel[m.slot()], m.selIx[m.slot()] = m.rows()[i].ID, i
	vis := m.layout().visibleRows()
	top := min(m.top[m.slot()], i)
	if i >= top+vis {
		top = i - vis + 1
	}
	m.top[m.slot()] = min(max(top, 0), max(len(m.rows())-vis, 0))
}

// setSnapshot replaces the list; the daemon owns the order.
func (m *Model) setSnapshot(s ipc.SnapshotResult) {
	m.jobs, m.summary, m.seq = s.Jobs, s.Summary, s.Seq
}

// addSpeed appends one sparkline sample, keeping ui.sparkline_seconds of them.
func (m *Model) addSpeed(v int64) {
	m.speeds = append(m.speeds, v)
	if n := len(m.speeds) - m.o.Settings.UI.SparklineSeconds; n > 0 {
		m.speeds = slices.Clone(m.speeds[n:])
	}
}

// patch applies a progress frame to the rows it names, in the tabs and
// in the filter's results.
func (m *Model) patch(f daemon.Frame) {
	m.summary = f.Summary
	patchJobs(m.jobs, f.Items)
	patchJobs(m.filter.results, f.Items)
}

func patchJobs(jobs []*store.Job, items []daemon.ProgressItem) {
	for _, it := range items {
		i := slices.IndexFunc(jobs, func(j *store.Job) bool { return j.ID == it.ID })
		if i < 0 {
			continue
		}
		j := *jobs[i]
		j.DoneBytes, j.SpeedDown, j.SpeedUp, j.ETASeconds = &it.Done, it.Down, it.Up, nil
		if it.Total > 0 {
			j.TotalBytes = &it.Total
		}
		if it.ETA != nil {
			s := int64(*it.ETA / time.Second)
			j.ETASeconds = &s
		}
		jobs[i] = &j
	}
}

// note is the line printed after quitting while downloads go on.
func (m Model) note() string {
	switch n := m.summary.Continuing; n {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf(fmtNoteOne, m.o.Prog)
	default:
		return fmt.Sprintf(fmtNoteMany, n, m.o.Prog)
	}
}
