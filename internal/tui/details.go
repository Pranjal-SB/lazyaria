package tui

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

const (
	detailsDebounce = 150 * time.Millisecond // after the selection moves
	detailsEvery    = time.Second            // at most this often while a job runs
	pieceRows       = 2
	detailFiles     = 5
	detailEvents    = 5
)

type (
	detailsMsg struct {
		gen int
		id  string
		d   daemon.Details
		err error
	}
	detailsTickMsg struct{ seq int }
)

// watchDetails keeps the details of the selected job fresh while the pane
// is visible: shortly after the selection moves, and when a frame or a
// snapshot touches the job.
// shortcut: details poll at most 1 Hz while visible, upgrade to a details push if it costs too much
func (m *Model) watchDetails(msg tea.Msg) tea.Cmd {
	j := m.selected()
	if j == nil || m.d == nil || m.layout().details.w == 0 {
		m.detID, m.detDue, m.detAgain = "", false, false
		return nil
	}
	if j.ID != m.detID {
		m.detID, m.detDue, m.detTop = j.ID, true, 0
		m.detSeq++
		seq := m.detSeq
		return tea.Tick(detailsDebounce, func(time.Time) tea.Msg { return detailsTickMsg{seq} })
	}
	switch msg := msg.(type) {
	case detailsTickMsg:
		if msg.seq == m.detSeq {
			m.detDue = false
			return m.fetchDetails()
		}
	case frameMsg:
		if slices.ContainsFunc(msg.f.Items, func(it daemon.ProgressItem) bool { return it.ID == j.ID }) {
			return m.refreshDetails()
		}
	case snapshotMsg:
		return m.refreshDetails()
	case detailsMsg:
		// The call that just ended may have read the job before a change
		// that came while it ran: fetch once more, at once if the reply was
		// for another job, else within the limit.
		if m.detAgain {
			m.detAgain = false
			if msg.id != m.detID {
				return m.fetchDetails()
			}
			return m.refreshDetails()
		}
	}
	return nil
}

// refreshDetails fetches now when the last fetch is old enough, else once
// it is. While a call runs it only notes the change (see fetchDetails).
func (m *Model) refreshDetails() tea.Cmd {
	if m.detDue {
		return nil
	}
	if m.detBusy {
		m.detAgain = true
		return nil
	}
	wait := detailsEvery - m.now().Sub(m.detAt)
	if wait <= 0 {
		return m.fetchDetails()
	}
	m.detDue = true
	seq := m.detSeq
	return tea.Tick(wait, func(time.Time) tea.Msg { return detailsTickMsg{seq} })
}

// fetchDetails starts a details call, one at a time: while one runs, a
// slow daemon would otherwise pile calls up. The change is fetched once
// that call ends.
func (m *Model) fetchDetails() tea.Cmd {
	if m.detBusy {
		m.detAgain = true
		return nil
	}
	m.detAt, m.detBusy = m.now(), true
	gen, d, id, cells := m.gen, m.d, m.detID, max(m.layout().details.w-4, 1)*pieceRows
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		r, err := d.Details(ctx, id, cells)
		return detailsMsg{gen, id, r, err}
	})
}

// gotDetails keeps a reply for the job still selected, from the current
// connection; a reply from an older one ends no call of this one.
func (m *Model) gotDetails(msg detailsMsg) {
	if msg.gen != m.gen {
		return
	}
	m.detBusy = false
	if msg.err == nil && msg.id == m.detID {
		m.det = msg.d
	}
}

// selectedDetails is the last reply for the selected job with the job as
// the list has it now, which frames keep current.
func (m Model) selectedDetails() daemon.Details {
	j := m.selected()
	d := m.det
	if j == nil || d.Job == nil || d.Job.ID != j.ID {
		d = daemon.Details{}
	}
	d.Job = j
	return d
}

// hiddenEvents are kinds kept for `show --json` and the log, but noise in
// the pane: "engine-added" only names aria2's internal download id.
var hiddenEvents = []string{"engine-added"}

type detailOpts struct {
	width int // cells for the text, padding excluded
	si    bool
	links bool // where it is saved and where it came from are OSC 8 links
	now   time.Time
}

// renderDetails is the details pane's text: what the job is, where it
// goes, where it comes from, the piece map, connections, files and what
// happened.
func renderDetails(t Theme, d daemon.Details, o detailOpts) string {
	j := d.Job
	if j == nil || o.width < 1 {
		return ""
	}
	w := o.width
	var lines []string
	add := func(s ...string) { lines = append(lines, s...) }
	head := func(s string) { add("", t.muted.Render(s)) }

	add(t.bold.Render(midTrunc(j.Name, w, t.G.ellipsis)))
	facts := []string{fmt.Sprintf(fmtNum, j.Num), t.role(j.State).Render(t.G.icon(j.State) + " " + j.Label)}
	if p, ok := percent(j); ok && j.State != store.Done && j.State != store.Seeding {
		facts = append(facts, fmt.Sprintf(fmtPercent, p))
	}
	add(truncate(strings.Join(facts, " · "), w, t.G.ellipsis))
	if s := sizeText(j, o.si); s != "" {
		add(s)
	}
	if j.State == store.Active && j.SpeedDown > 0 {
		s := fmt.Sprintf(fmtSpeed, textutil.Bytes(j.SpeedDown, o.si))
		if j.ETASeconds != nil {
			s += ", " + fmt.Sprintf(fmtLeft, textutil.Duration(time.Duration(*j.ETASeconds)*time.Second))
		}
		add(s)
	}
	if s := limitText(j.LimitDown, j.LimitUp); s != "" {
		add(truncate(fmt.Sprintf(fmtSpeedLimitLine, s), w, t.G.ellipsis))
	}
	if j.Kind == "torrent" || j.Kind == "magnet" {
		if s := seedText(j.Options); s != "" {
			add(truncate(s, w, t.G.ellipsis))
		}
	}
	if firstLastOn(j) {
		add(textFirstLast)
	}
	if reason := failureText(j); reason != "" {
		for _, l := range strings.Split(lipgloss.Wrap(reason, w, " "), "\n") {
			add(t.bad.Render(l))
		}
	}

	head(headSavedTo)
	// a finished job links its file, the daemon's path for it; others their folder
	where := truncate(j.Dir, w, t.G.ellipsis)
	target := j.Dir
	if j.Path != "" {
		where, target = midTrunc(j.Path, w, t.G.ellipsis), j.Path
	}
	add(linked(where, target, o.links, fileLink))
	if len(j.URIs) > 0 {
		head(headFrom)
		add(linked(midTrunc(textutil.StripUserinfo(j.URIs[0], "***@"), w, t.G.ellipsis), j.URIs[0], o.links, safeLink))
	}

	if len(d.Segments) > 0 {
		head(headPieces)
		for i := 0; i < len(d.Segments) && i < pieceRows*w; i += w {
			add(pieceRow(t, d.Segments[i:min(i+w, len(d.Segments))]))
		}
		g := t.G.pieces
		add("")
		add(truncate(t.ok.Render(g[0])+" "+t.muted.Render(legendDone)+"  "+t.accent.Render(g[1])+" "+t.muted.Render(legendNow)+
			"  "+t.muted.Render(g[2]+" "+legendNotYet), w, ""))
	}

	if len(d.Servers) > 0 || d.Peers > 0 {
		head(headConnections)
		hs := hostCounts(d.Servers)
		hw := 0
		for _, h := range hs {
			hw = max(hw, lipgloss.Width(h.host))
		}
		for _, h := range hs {
			add(truncate(fmt.Sprintf("%-*s  %s", hw, h.host, plural(h.n, fmtConnOne, fmtConnMany)), w, t.G.ellipsis))
		}
		if d.Peers > 0 {
			add(plural(d.Peers, fmtPeerOne, fmtPeerMany))
		}
	}

	if j.Kind == "torrent" && len(d.Files) > 0 {
		head(headFiles)
		for _, f := range d.Files[:min(len(d.Files), detailFiles)] {
			pct := 0
			if f.Length > 0 {
				pct = int(f.Done * 100 / f.Length)
			}
			name := f.Path[strings.LastIndexByte(f.Path, '/')+1:]
			add(truncate(fmt.Sprintf("%4s  %9s  %s", fmt.Sprintf(fmtPercent, pct), textutil.Bytes(f.Length, o.si), name), w, t.G.ellipsis))
		}
		if n := len(d.Files) - detailFiles; n > 0 {
			add(t.muted.Render(fmt.Sprintf(fmtMoreFiles, n)))
		}
	}

	evs := slices.DeleteFunc(slices.Clone(d.Events), func(e daemon.DetailEvent) bool { return slices.Contains(hiddenEvents, e.Kind) })
	if len(evs) > 0 {
		head(headHistory)
		for _, e := range evs[max(len(evs)-detailEvents, 0):] {
			add(truncate(t.muted.Render(fmt.Sprintf("%-11s", ago(o.now, e.At)))+" "+historyText(e), w, t.G.ellipsis))
		}
	}
	return strings.Join(lines, "\n")
}

// failureText is why a failed job failed, in plain words: the reason for
// its error kind when there is one, else what aria2 said.
func failureText(j *store.Job) string {
	if j.ErrorKind != nil {
		if r, ok := errorReasons[*j.ErrorKind]; ok {
			return r
		}
		if code, ok := strings.CutPrefix(*j.ErrorKind, "http-"); ok && code != "unknown" {
			return fmt.Sprintf(fmtServerError, code)
		}
	}
	if j.ErrorMsg != nil {
		return *j.ErrorMsg
	}
	return ""
}

// historyText says one history event in plain words.
func historyText(e daemon.DetailEvent) string {
	switch e.Kind {
	case "moved":
		if w, ok := movedWords[e.Detail]; ok {
			return w
		}
	case "readded", "captured", "added", "trashed-existing":
		return historyWords[e.Kind]
	case "error":
		if w, ok := errorShort[e.Detail]; ok {
			return textHistoryFail + ": " + w
		}
		return textHistoryFail
	}
	s := strings.ReplaceAll(e.Kind, "-", " ")
	if e.Detail != "" {
		s += " " + e.Detail
	}
	return s
}

// linked makes text an OSC 8 link to target when links are on and the
// target passes check; otherwise the text stays plain.
func linked(text, target string, on bool, check func(string) (string, bool)) string {
	if l, ok := check(target); on && ok {
		return lipgloss.NewStyle().Hyperlink(l).Render(text)
	}
	return text
}

// pieceCells draws one cell per segment: done, started or not yet.
func pieceCells(segments []int, g Glyphs) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteString(g.pieces[pieceKind(s)])
	}
	return b.String()
}

func pieceKind(s int) int {
	switch {
	case s >= 100:
		return 0
	case s > 0:
		return 1
	}
	return 2
}

// pieceRow colours runs of cells: done green, started blue, the rest muted.
func pieceRow(t Theme, segments []int) string {
	styles := [3]lipgloss.Style{t.ok, t.accent, t.muted}
	var b strings.Builder
	for i := 0; i < len(segments); {
		k, n := pieceKind(segments[i]), 1
		for i+n < len(segments) && pieceKind(segments[i+n]) == k {
			n++
		}
		b.WriteString(styles[k].Render(pieceCells(segments[i:i+n], t.G)))
		i += n
	}
	return b.String()
}

type hostCount struct {
	host string
	n    int
}

// hostCounts groups the server links by host, in the order first seen.
func hostCounts(servers []string) []hostCount {
	var out []hostCount
	for _, s := range servers {
		h := textutil.StripUserinfo(s, "")
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			h = u.Hostname()
		}
		if i := slices.IndexFunc(out, func(c hostCount) bool { return c.host == h }); i >= 0 {
			out[i].n++
		} else {
			out = append(out, hostCount{h, 1})
		}
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

// The torrent views of the details pane.
const (
	detInfo = iota
	detPeers
	detTrackers
	detTabGap = 3 // cells between the switcher's labels
)

func isTorrent(j *store.Job) bool { return j.Kind == "torrent" || j.Kind == "magnet" }

// pinned is how many lines the pane keeps above the scrolling text: the
// switcher of a torrent.
func (m Model) pinned() int {
	if j := m.selected(); j != nil && isTorrent(j) {
		return 1
	}
	return 0
}

// detTabLabels are the switcher's labels, the counts in them.
func (m Model) detTabLabels() []string {
	d := m.selectedDetails()
	n := 0
	for _, t := range d.Trackers {
		n += len(t)
	}
	return []string{tabDetInfo, fmt.Sprintf(fmtTabDetPeers, d.Peers), fmt.Sprintf(fmtTabDetTrackers, n)}
}

func (m Model) detTabWidths() []int {
	var ws []int
	for _, l := range m.detTabLabels() {
		ws = append(ws, lipgloss.Width(l))
	}
	return ws
}

// detailsView is the pane's lines: a torrent's switcher, then the text from
// the scroll offset on.
func (m Model) detailsView(l layout) string {
	head, body := m.detailsParts(l)
	body = body[min(m.detTop, len(body)-1):]
	if m.pinned() == 0 {
		return strings.Join(body, "\n")
	}
	return head + "\n" + strings.Join(body, "\n")
}

// detailsParts is all of the pane's lines, padded: the switcher (torrents
// only) and the scrolling text of the current view.
func (m Model) detailsParts(l layout) (string, []string) {
	d := m.selectedDetails()
	if d.Job == nil {
		return "", []string{""}
	}
	w := l.details.w - 4
	var s, head string
	switch view := m.detView; {
	case !isTorrent(d.Job) || view == detInfo:
		s = renderDetails(m.theme, d, detailOpts{width: w, si: m.o.Settings.UI.Units == "si",
			links: m.o.Settings.UI.OSCLinks && !m.dumb, now: m.now()})
	case view == detPeers:
		s = renderPeers(m.theme, d, w, m.o.Settings.UI.Units == "si")
	default:
		s = renderTrackers(m.theme, d, w)
	}
	if isTorrent(d.Job) {
		var tabs []string
		for i, t := range m.detTabLabels() {
			if i == m.detView {
				t = m.theme.accent.Bold(true).Render(t)
			} else {
				t = m.theme.muted.Render(t)
			}
			tabs = append(tabs, t)
		}
		head = " " + strings.Join(tabs, strings.Repeat(" ", detTabGap))
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = " " + lines[i]
	}
	return head, lines
}

// renderPeers lists the connected peers, the fastest first.
func renderPeers(t Theme, d daemon.Details, w int, si bool) string {
	if len(d.PeerList) == 0 {
		return t.muted.Render(lipgloss.Wrap(textNoPeers, w, " "))
	}
	peers := slices.Clone(d.PeerList)
	slices.SortStableFunc(peers, func(a, b daemon.DetailPeer) int { return int(b.Down - a.Down) })
	var lines []string
	for _, p := range peers {
		client := p.Client
		if client == "" {
			client = textUnknownClient
		}
		seed := ""
		if p.Seeder {
			seed = " " + textSeedMark
		}
		lines = append(lines, truncate(fmt.Sprintf(fmtPeerLine, p.Addr, client, seed), w, t.G.ellipsis),
			truncate(t.muted.Render(fmt.Sprintf(fmtPeerStats, fmt.Sprintf(fmtPercent, p.Progress),
				t.G.down, fmt.Sprintf(fmtSpeed, textutil.Bytes(p.Down, si)), t.G.up, fmt.Sprintf(fmtSpeed, textutil.Bytes(p.Up, si)))), w, t.G.ellipsis))
	}
	return strings.Join(lines, "\n")
}

// renderTrackers lists the announce tiers, then whether DHT is on.
func renderTrackers(t Theme, d daemon.Details, w int) string {
	var lines []string
	for i, tier := range d.Trackers {
		lines = append(lines, t.muted.Render(fmt.Sprintf(fmtTier, i+1)))
		for _, u := range tier {
			lines = append(lines, midTrunc(u, w, t.G.ellipsis))
		}
	}
	dht := textDHTOff
	if d.DHT {
		dht = textDHTOn
	}
	lines = append(lines, "", dht, t.muted.Render(lipgloss.Wrap(textTrackersNote, w, " ")))
	return strings.Join(lines, "\n")
}
