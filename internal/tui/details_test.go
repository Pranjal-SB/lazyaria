package tui

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestPieceCells(t *testing.T) {
	g := NewTheme("unicode").G
	if got := pieceCells([]int{100, 99, 50, 1, 0}, g); got != "█▒▒▒░" {
		t.Fatalf("unicode cells %q", got)
	}
	if got := pieceCells([]int{100, 40, 0}, NewTheme("ascii").G); got != "#+." {
		t.Fatalf("ascii cells %q", got)
	}
}

// httpDetails is what the daemon sends for the ubuntu download: two
// servers, a piece map in progress and a few events.
func httpDetails() daemon.Details {
	d := daemon.Details{Pieces: 1536}
	for i := range 16 {
		host := "https://releases.example.com/ubuntu.iso"
		if i >= 10 {
			host = "https://mirror.example.org/ubuntu.iso"
		}
		d.Servers = append(d.Servers, host)
	}
	for i := range 2 * 36 {
		switch {
		case i < 50:
			d.Segments = append(d.Segments, 100)
		case i < 55:
			d.Segments = append(d.Segments, 40)
		default:
			d.Segments = append(d.Segments, 0)
		}
	}
	d.Events = []daemon.DetailEvent{
		{At: goldenNow.Add(-30 * time.Minute), Kind: "added"},
		{At: goldenNow.Add(-22 * time.Minute), Kind: "paused"},
		{At: goldenNow.Add(-21 * time.Minute), Kind: "resumed"},
	}
	return d
}

func torrentDetails() daemon.Details {
	d := daemon.Details{Peers: 12, Pieces: 2800, Segments: make([]int, 72)}
	for i := range d.Segments {
		d.Segments[i] = 100
	}
	for i := range 7 {
		d.Files = append(d.Files, daemon.DetailFile{Path: "debian/pool/part-" + string(rune('a'+i)) + ".deb", Length: 100 * mib, Done: 100 * mib, Selected: true})
	}
	d.Events = []daemon.DetailEvent{{At: goldenNow.Add(-3 * time.Hour), Kind: "added"}, {At: goldenNow.Add(-2 * time.Hour), Kind: "done"}}
	return d
}

func detailsDaemon() *fakeDaemon {
	d := sampleDaemon()
	d.details = map[string]daemon.Details{
		"ubuntu-26.04-desktop-amd64.iso":  httpDetails(),
		"debian-13.0.0-amd64-netinst.iso": torrentDetails(),
	}
	return d
}

// Frames fetch the details at most once per detailsEvery, however many
// arrive.
func TestDetailsFetchLimited(t *testing.T) {
	t.Parallel() // mostly sleeps; the limit below follows the time it took
	start := time.Now()
	d := newFakeDaemon(job(1, "a.iso", store.Active, daemon.ActPause))
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, "a.iso")
	waitFor(t, "the first details call", func() bool { return d.detailsCalls.Load() == 1 })
	for range 10 {
		u.Send(frameMsg{f: daemon.Frame{Items: []daemon.ProgressItem{{ID: "a.iso", Done: 1, Total: 10}}}})
		time.Sleep(80 * time.Millisecond)
	}
	// Each fetch after the first starts at least detailsEvery after the
	// one before, and the first started after start.
	n, most := d.detailsCalls.Load()-1, int32(time.Since(start)/detailsEvery)
	if n > most {
		t.Fatalf("%d details calls after the first in %v, want at most %d", n, time.Since(start).Round(time.Millisecond), most)
	}
	waitFor(t, "a details call after the frames", func() bool { return d.detailsCalls.Load() >= 2 })
	u.quit(t)
}

// With the pane closed on a narrow terminal nothing is fetched.
func TestDetailsNotFetchedWhenHidden(t *testing.T) {
	t.Parallel() // mostly sleeps
	d := newFakeDaemon(job(1, "a.iso", store.Active, daemon.ActPause))
	u := startTUI(t, options(t, d), 90, 30)
	u.waitFor(t, "a.iso")
	for range 5 {
		u.Send(frameMsg{f: daemon.Frame{Items: []daemon.ProgressItem{{ID: "a.iso", Done: 1, Total: 10}}}})
	}
	time.Sleep(400 * time.Millisecond)
	if n := d.detailsCalls.Load(); n != 0 {
		t.Fatalf("%d details calls with the pane hidden", n)
	}
	u.Send(key("enter"))
	waitFor(t, "a details call once the pane opens", func() bool { return d.detailsCalls.Load() == 1 })
	u.quit(t)
}

func TestDetailsGolden(t *testing.T) {
	for _, tc := range []goldenCase{
		{name: "details_http_120x32_ansi", w: 120, h: 32, d: detailsDaemon(), wait: "10 connections"},
		{name: "details_torrent_120x32_ansi", w: 120, h: 32, d: detailsDaemon(), keys: []tea.Msg{key("3")}, wait: "12 peers"},
	} {
		tc.profile = colorprofile.ANSI
		t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
	}
}

// A server link url.Parse rejects is still shown without its password.
func TestHostCountsHideCredentials(t *testing.T) {
	for _, h := range hostCounts([]string{"ftp://user:se cret@host/%zz"}) {
		if strings.Contains(h.host, "se cret") || strings.Contains(h.host, "user") {
			t.Fatalf("host %q shows the credentials", h.host)
		}
	}
}

// J and K scroll a details pane too short for its text, within its ends.
func TestDetailsScrollKeys(t *testing.T) {
	m := sampleModel(t, 120, 24)
	m.det = httpDetails()
	m.det.Job = m.selected()
	if m.detailsMaxTop() == 0 {
		t.Fatal("the details fit; the test needs them to scroll")
	}
	for i, tc := range []struct {
		key  string
		want int
	}{{"K", 0}, {"J", 1}, {"J", 2}, {"K", 1}} {
		if m = update(m, key(tc.key)); m.detTop != tc.want {
			t.Fatalf("step %d (%s): top %d, want %d", i, tc.key, m.detTop, tc.want)
		}
	}
	for range 50 {
		m = update(m, key("J"))
	}
	if m.detTop != m.detailsMaxTop() {
		t.Fatalf("top %d past the end %d", m.detTop, m.detailsMaxTop())
	}
}

// The error shows in full over as many lines as it needs, and the event
// that only names aria2's internal id stays out of the history.
func TestDetailsWrapsErrorHidesEngineEvent(t *testing.T) {
	msg := "Name resolution for downloads.example.invalid failed: Name or service not known"
	j := job(3, "x.iso", store.Error)
	j.ErrorMsg = &msg
	d := daemon.Details{Job: j, Events: []daemon.DetailEvent{
		{At: goldenNow, Kind: "added"}, {At: goldenNow, Kind: "engine-added", Detail: "2089b05ecca3d829"},
	}}
	out := ansi.Strip(renderDetails(NewTheme("unicode"), d, detailOpts{width: 30, now: goldenNow}))
	if got := strings.Join(strings.Fields(out), " "); !strings.Contains(got, msg) {
		t.Fatalf("the error is cut:\n%s", out)
	}
	if strings.Contains(out, "2089b05e") || strings.Contains(out, "engine") || !strings.Contains(out, "added") {
		t.Fatalf("history:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if ansi.StringWidth(l) > 30 {
			t.Fatalf("line wider than the pane: %q", l)
		}
	}
}

// A change while a details call runs is fetched once that call ends, the
// newest reply is the one kept, a reply from an older connection or for
// another job replaces nothing, and the program reports itself busy until
// the newest reply is in.
func TestDetailsKeepNewestReply(t *testing.T) {
	a := job(1, "a.iso", store.Active, daemon.ActPause)
	d := newFakeDaemon(a)
	m := connectedModel(t, 120, 32, d)
	m = update(m, detailsTickMsg{m.detSeq}) // the first call starts
	m.detAt = m.detAt.Add(-detailsEvery)    // the limit holds nothing back below
	m = update(m, snapshotMsg{gen: m.gen, snap: d.snap, limit: m.limit()})
	if !m.detAgain {
		t.Fatal("a change while a call runs was not noted")
	}
	busy := func() bool {
		reply := make(chan Probe, 1)
		m = update(m, AskProbe(reply))
		return (<-reply).Busy
	}
	older, newer := daemon.Details{Job: a, Peers: 1}, daemon.Details{Job: a, Peers: 2}
	m = update(m, detailsMsg{gen: m.gen, id: a.ID, d: older})
	if m.det.Peers != 1 || !m.detBusy || m.detAgain {
		t.Fatalf("after the first reply: %d peers, busy %v, again %v; want 1, the second call running, nothing noted", m.det.Peers, m.detBusy, m.detAgain)
	}
	if !busy() {
		t.Fatal("not busy while the second call runs")
	}
	m = update(m, detailsMsg{gen: m.gen, id: a.ID, d: newer},
		detailsMsg{gen: m.gen - 1, id: a.ID, d: older}, detailsMsg{gen: m.gen, id: "other", d: older})
	if m.det.Peers != 2 {
		t.Fatalf("the pane holds the reply with %d peers, want the newest (2)", m.det.Peers)
	}
	if busy() {
		t.Fatal("busy with the newest reply in")
	}
}

// slowDetails answers Details slower than the job changes, counting the
// calls in flight; each reply names its call in its peer count.
type slowDetails struct {
	*fakeDaemon
	took             time.Duration
	calls, now, most atomic.Int32
}

func (s *slowDetails) Details(ctx context.Context, id string, cells int) (daemon.Details, error) {
	n := s.now.Add(1)
	defer s.now.Add(-1)
	for m := s.most.Load(); n > m && !s.most.CompareAndSwap(m, n); m = s.most.Load() {
	}
	time.Sleep(s.took)
	d, err := s.fakeDaemon.Details(ctx, id, cells)
	d.Peers = int(s.calls.Add(1))
	return d, err
}

// A details call slower than the job's changes still updates the pane with
// each reply, and only one call runs at a time.
func TestDetailsSlowCallStillUpdates(t *testing.T) {
	t.Parallel() // mostly sleeps
	s := &slowDetails{fakeDaemon: newFakeDaemon(job(1, "a.iso", store.Active, daemon.ActPause)), took: detailsEvery + 200*time.Millisecond}
	u := startTUI(t, options(t, s), 120, 32)
	u.waitFor(t, "a.iso")
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { // the job changes every 100 ms
		defer close(done)
		for i := int64(1); ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
				u.Send(frameMsg{f: daemon.Frame{Items: []daemon.ProgressItem{{ID: "a.iso", Done: i, Total: 1000}}}})
			}
		}
	}()
	u.waitFor(t, "2 peers")
	u.waitFor(t, "3 peers")
	close(stop)
	<-done
	if n := s.most.Load(); n != 1 {
		t.Fatalf("%d details calls ran at once, want 1", n)
	}
	u.quit(t)
}

// peersDetails is torrentDetails with one peer and two tiers of trackers.
func peersDetails() daemon.Details {
	d := torrentDetails()
	d.Peers = 1
	d.PeerList = []daemon.DetailPeer{{Addr: "127.0.0.1:54681", Client: "aria2 1.37.0", Down: 2 * mib, Up: 512 * kib, Progress: 100, Seeder: true}}
	d.Trackers = [][]string{{"http://a.example", "http://b.example"}, {"udp://c.example"}}
	d.DHT = true
	return d
}

// torrentModel has the seeding torrent selected with its details in.
func torrentModel(t *testing.T, w, h int, d daemon.Details) Model {
	t.Helper()
	m := update(sampleModel(t, w, h), key("3"))
	m.det = d
	m.det.Job = m.selected()
	if m.selected() == nil || m.selected().Kind != "torrent" {
		t.Fatalf("selected %+v, want the torrent", m.selected())
	}
	return m
}

func paneText(m Model) string { return ansi.Strip(m.detailsView(m.layout())) }

// flat is the pane's text on one line, so a wrapped sentence still matches.
func flat(m Model) string { return strings.Join(strings.Fields(paneText(m)), " ") }

func TestDetailsViewSwitch(t *testing.T) {
	m := torrentModel(t, 120, 40, peersDetails())
	lines := strings.Split(paneText(m), "\n")
	for _, want := range []string{tabDetInfo, fmt.Sprintf(fmtTabDetPeers, 1), fmt.Sprintf(fmtTabDetTrackers, 3)} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("first line %q lacks %q", lines[0], want)
		}
	}
	m = update(m, key("v"))
	out := paneText(m)
	for _, want := range []string{"127.0.0.1:54681", "aria2 1.37.0", "100%", "2.0 MiB/s", "512.0 KiB/s", textSeedMark} {
		if !strings.Contains(out, want) {
			t.Fatalf("peers view lacks %q:\n%s", want, out)
		}
	}
	m = update(m, key("v"))
	out = flat(m)
	for _, want := range []string{fmt.Sprintf(fmtTier, 1), fmt.Sprintf(fmtTier, 2), "http://a.example", "udp://c.example", textDHTOn, textTrackersNote} {
		if !strings.Contains(out, want) {
			t.Fatalf("trackers view lacks %q:\n%s", want, out)
		}
	}
	m = update(m, key("v"))
	if m.detView != detInfo || !strings.Contains(paneText(m), headSavedTo) {
		t.Fatalf("view %d, want the info view:\n%s", m.detView, paneText(m))
	}

	l := m.layout()
	x := l.details.x + 2 + len(tabDetInfo) + 3 + 1
	m = click(m, x, l.details.y+1)
	if m.detView != detPeers {
		t.Fatalf("view %d after a click on the peers label, want %d", m.detView, detPeers)
	}
}

func TestDetailsViewNoPeers(t *testing.T) {
	d := peersDetails()
	d.PeerList, d.Peers = nil, 0
	m := update(torrentModel(t, 120, 40, d), key("v"))
	if out := flat(m); !strings.Contains(out, textNoPeers) {
		t.Fatalf("no-peers view:\n%s", out)
	}
}

func TestDetailsViewHTTP(t *testing.T) {
	m := sampleModel(t, 120, 24) // the first tab selects an HTTP job
	m.det = httpDetails()
	m.det.Job = m.selected()
	if m.selected().Kind == "torrent" {
		t.Fatal("selected a torrent")
	}
	before := paneText(m)
	if strings.Contains(before, tabDetInfo) {
		t.Fatalf("an HTTP job shows the switcher:\n%s", before)
	}
	if m = update(m, key("v")); m.detView != detInfo || paneText(m) != before {
		t.Fatalf("v changed an HTTP job's pane (view %d)", m.detView)
	}

	// The last text line stays inside the pane at the end of the scroll, for an
	// HTTP job and for each view of a torrent; a torrent's switcher stays on top.
	lastInside := func(m Model, what string) {
		t.Helper()
		m.detTop = m.detailsMaxTop()
		lines := strings.Split(paneText(m), "\n")
		last := -1
		for i, l := range lines {
			if strings.TrimSpace(l) != "" {
				last = i
			}
		}
		if h := m.layout().details.h - 2; last >= h {
			t.Fatalf("%s: last line at %d, pane holds %d:\n%s", what, last, h, strings.Join(lines, "\n"))
		}
		_, body := m.detailsParts(m.layout())
		if want := strings.TrimSpace(ansi.Strip(body[len(body)-1])); want != "" && !strings.Contains(paneText(m), want) {
			t.Fatalf("%s: last line %q not shown", what, want)
		}
		if m.pinned() == 1 && !strings.Contains(lines[0], tabDetInfo) {
			t.Fatalf("%s: switcher scrolled away: %q", what, lines[0])
		}
	}
	lastInside(m, "http")
	m = torrentModel(t, 120, 24, peersDetails())
	if m.detailsMaxTop() == 0 {
		t.Fatal("the info view fits; the test needs it to scroll")
	}
	for v := range 3 {
		m.detView = v
		lastInside(m, fmt.Sprint("view ", v))
	}
}

// With ASCII glyphs the peer speeds use v and ^, never the arrows.
func TestDetailsPeersASCII(t *testing.T) {
	out := ansi.Strip(renderPeers(NewTheme("ascii"), peersDetails(), 60, false))
	if !strings.Contains(out, "v2.0 MiB/s") || !strings.Contains(out, "^512.0 KiB/s") || strings.ContainsAny(out, "↓↑") {
		t.Fatalf("peers view with ascii glyphs:\n%s", out)
	}
}
