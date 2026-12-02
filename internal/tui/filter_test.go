package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func typeText(u tui, s string) {
	for _, r := range s {
		u.Send(key(string(r)))
	}
}

// searches are the fake's recorded Search calls.
func searches(d *fakeDaemon) []string {
	return slices.DeleteFunc(d.called(), func(c string) bool { return !strings.HasPrefix(c, "search ") })
}

func TestFilterCallsSearchDebounced(t *testing.T) {
	d := sampleDaemon()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	typeText(u, "ubu")
	u.waitFor(t, `Results for "ubu" (1)`)
	time.Sleep(2 * filterDebounce)
	u.quit(t)
	if got := searches(d); !slices.Equal(got, []string{"search ubu 200 0"}) {
		t.Fatalf("searches %q, want one for the whole word", got)
	}
}

func TestFilterStaleReplyDropped(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), key("u"))
	m.filter.gen++ // typed again since the search went out
	m = update(m, searchMsg{conn: m.gen, req: 1, gen: m.filter.gen - 1, query: "u", jobs: []*store.Job{job(1, "u.iso", store.Done)}})
	if m.filter.query != "" || m.filter.results != nil {
		t.Fatalf("a stale reply was shown: %q %v", m.filter.query, m.filter.results)
	}
}

func TestFilterEscRestoresTabs(t *testing.T) {
	d := sampleDaemon()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	typeText(u, "paper")
	u.waitFor(t, `Results for "paper" (1)`)
	u.Send(key("enter"))
	u.Send(key("esc"))
	u.waitFor(t, tabDownloading+" 3")
	m := u.quit(t)
	if m.filter.on || m.selected() == nil || m.selected().State != store.Active {
		t.Fatalf("after esc: filter %v, selected %v", m.filter.on, m.selected())
	}
}

func TestFilterEmptyQueryGoesBack(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), key("u"))
	m = update(m, searchMsg{conn: m.gen, req: 1, gen: m.filter.gen, query: "u", jobs: []*store.Job{job(1, "u.iso", store.Done)}})
	if len(m.rows()) != 1 {
		t.Fatalf("rows %v, want the result", m.rows())
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if len(m.rows()) != 3 || m.rows()[0].State != store.Active {
		t.Fatalf("an empty query shows %v, want the tab", m.rows())
	}
	m = update(m, key("enter"))
	if m.filter.on {
		t.Fatal("enter on an empty query kept the filter")
	}
}

func TestFilterResultsPatchedByFrames(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), key("u"))
	r := job(1, "u.iso", store.Active)
	m = update(m, searchMsg{conn: m.gen, req: 1, gen: m.filter.gen, query: "u", jobs: []*store.Job{r}},
		frameMsg{gen: m.gen, f: daemon.Frame{Items: []daemon.ProgressItem{{ID: "u.iso", Done: 5, Total: 10, Down: 7}}}})
	if got := m.rows()[0]; got.DoneBytes == nil || *got.DoneBytes != 5 || got.SpeedDown != 7 {
		t.Fatalf("result row %+v not patched", got)
	}
}

func TestFilterRerunsOnEvent(t *testing.T) {
	d := sampleDaemon()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	typeText(u, "iso")
	u.waitFor(t, `Results for "iso" (3)`)
	d.mu.Lock()
	d.found = []*store.Job{job(30, "only.iso", store.Done)}
	d.mu.Unlock()
	d.ev <- daemon.Event{Type: "job.updated"}
	u.waitFor(t, `Results for "iso" (1)`)
	u.quit(t)
	if got := searches(d); len(got) != 2 {
		t.Fatalf("searches %q, want the first and one after the event", got)
	}
}

// A job the add chose to select that shows up after / was pressed must
// not close the field, or the next letters would run as keys.
func TestFilterIgnoresLateSelection(t *testing.T) {
	m := sampleModel(t, 120, 32)
	m.selWant = "late.iso"
	m = update(m, key("/"))
	snap := m.o.Settings.History.ListLimit
	jobs := append(sampleJobs(), job(30, "late.iso", store.Queued))
	m = update(m, snapshotMsg{gen: m.gen, limit: snap, snap: ipc.SnapshotResult{Jobs: jobs, Seq: m.seq, Summary: m.summary}}, key("q"))
	if !m.filter.on || m.filter.field.Value() != "q" {
		t.Fatalf("filter on %v, field %q after the late job came in", m.filter.on, m.filter.field.Value())
	}
}

// The field follows the terminal's width, so long text scrolls inside it.
func TestFilterFieldFollowsResize(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), tea.PasteMsg{Content: strings.Repeat("x", 200)})
	m = update(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if w := lipgloss.Width(m.filter.field.View()); w > 80-6+1 { // the text plus the cursor cell
		t.Fatalf("field %d cells wide at 80 columns", w)
	}
}

// Two searches for the same text can answer out of order; the older
// reply must not replace the newer one.
func TestFilterOlderSameQueryDropped(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), key("u"))
	d := m.d.(*fakeDaemon)
	first, second := m.searchCmd(), m.searchCmd()
	d.found = []*store.Job{job(1, "old.iso", store.Done)}
	older := first()
	d.found = []*store.Job{job(2, "new.iso", store.Done)}
	newer := second()
	m = update(m, newer, older)
	if len(m.rows()) != 1 || m.rows()[0].Name != "new.iso" {
		t.Fatalf("rows %v, want the newer reply's", m.rows())
	}
}

// A new connection may have changed while the old one was down.
func TestFilterRerunsOnReconnect(t *testing.T) {
	d1, d2 := sampleDaemon(), sampleDaemon()
	d2.found = []*store.Job{job(30, "only.iso", store.Done)}
	u := startTUI(t, options(t, d1, d2), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	typeText(u, "iso")
	u.waitFor(t, `Results for "iso" (3)`)
	close(d1.ev)
	u.waitFor(t, `Results for "iso" (1)`)
	u.quit(t)
}

func TestFilterPasteGoesToField(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), tea.PasteMsg{Content: "https://example.com/x.iso"})
	if m.add.open || m.filter.field.Value() != "https://example.com/x.iso" {
		t.Fatalf("paste: form open %v, field %q", m.add.open, m.filter.field.Value())
	}
}

func TestFilterLettersGoToField(t *testing.T) {
	m := update(sampleModel(t, 120, 32), key("/"), key("q"), key("a"), key("x"))
	if m.add.open || m.remove.open() || m.filter.field.Value() != "qax" {
		t.Fatalf("letters ran keys: form %v, remove %v, field %q", m.add.open, m.remove.open(), m.filter.field.Value())
	}
}

func TestFilterKeysActOnResults(t *testing.T) {
	d := sampleDaemon()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	typeText(u, "fedora")
	u.waitFor(t, `Results for "fedora" (1)`)
	u.Send(key("enter"))
	time.Sleep(selectionGuard) // the results moved the selection under the person
	u.Send(key("space"))
	waitFor(t, "a pause", func() bool { return slices.Contains(d.called(), "pause fedora-43-workstation.iso") })
	u.quit(t)
}

// Until the results for what was typed are in, the rows shown are the
// tab's or an older query's, so job keys do nothing.
func TestFilterKeysWaitForResults(t *testing.T) {
	d := sampleDaemon()
	d.gate = make(chan struct{}) // the results cannot beat the keys, however loaded the machine
	t.Cleanup(func() { close(d.gate) })
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	u.Send(key("z"))
	u.Send(key("enter"))
	u.Send(key("space"))
	u.Send(key("x"))
	waitFor(t, "the search", func() bool { return len(searches(d)) > 0 })
	time.Sleep(selectionGuard + filterDebounce) // the gate holds results back; this lets a wrong key act
	m := u.quit(t)
	for _, c := range d.called() {
		if strings.HasPrefix(c, "pause ") {
			t.Fatalf("space before the results paused: %q", d.called())
		}
	}
	if m.remove.open() {
		t.Fatal("x before the results opened the remove dialog")
	}
	if got := searches(d); len(got) == 0 {
		t.Fatal("enter did not search")
	}
}

// The job keys from the actions track wait for the results too.
func TestFilterActionKeysWaitForResults(t *testing.T) {
	var r execRecorder
	d := sampleDaemon()
	d.gate = make(chan struct{}) // the results cannot beat the keys, however loaded the machine
	t.Cleanup(func() { close(d.gate) })
	o := options(t, d)
	o.Exec = r.run
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("/"))
	u.Send(key("z"))
	u.Send(key("enter"))
	u.Send(key("y"))
	u.Send(key("l"))
	time.Sleep(selectionGuard + filterDebounce) // the gate holds results back; this lets a wrong key act
	m := u.quit(t)
	if len(r.args) > 0 || m.toast.text != "" {
		t.Fatalf("y before the results ran %q, toast %q", r.args, m.toast.text)
	}
	if m.prompt.open() {
		t.Fatal("l before the results opened the limit prompt")
	}
}

func TestFilterGolden(t *testing.T) {
	tc := goldenCase{name: "filter_120x32_ansi", w: 120, h: 32, d: sampleDaemon(), profile: colorprofile.ANSI,
		keys: []tea.Msg{key("/"), key("u"), key("b"), key("u")}, wait: `Results for "ubu"`}
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}

// idsDaemon finds any job by id, loaded or not, as the daemon does.
type idsDaemon struct {
	*fakeDaemon
	byID map[string]*store.Job
}

func (d idsDaemon) List(ctx context.Context, history bool, limit int, ids ...string) (ipc.SnapshotResult, error) {
	if len(ids) == 0 {
		return d.fakeDaemon.List(ctx, history, limit)
	}
	d.record(fmt.Sprintf("list %d %s", limit, strings.Join(ids, " ")))
	var s ipc.SnapshotResult
	for _, id := range ids {
		if j := d.byID[id]; j != nil {
			c := *j
			s.Jobs = append(s.Jobs, &c)
		}
	}
	return s, nil
}

// oldDupDaemon knows every link as #9 old.pdf, a job past the loaded rows.
func oldDupDaemon(byID map[string]*store.Job) idsDaemon {
	d := sampleDaemon()
	d.add = func(context.Context, daemon.AddParams) (*store.Job, error) {
		return nil, &daemon.DuplicateError{Existing: &store.Job{ID: "old.pdf", Num: 9, Name: "old.pdf", State: store.Done}}
	}
	return idsDaemon{d, byID}
}

// pressShowIt adds a link the daemon already has and answers "Show it".
func pressShowIt(t *testing.T, d Daemon) tui {
	t.Helper()
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(tea.PasteMsg{Content: "https://example.com/files/old.pdf"})
	u.waitFor(t, titleAdd)
	u.Send(key("enter"))
	u.waitFor(t, "Already in the list")
	u.Send(tea.KeyPressMsg{Code: tea.KeyRight})
	u.Send(key("enter"))
	return u
}

func TestShowItVanishedPinsJob(t *testing.T) {
	d := oldDupDaemon(map[string]*store.Job{"old.pdf": job(9, "old.pdf", store.Done, daemon.ActRemove)})
	u := pressShowIt(t, d)
	u.waitFor(t, "#9 old.pdf")
	u.Send(key("x")) // job keys act on the pinned job
	u.waitFor(t, titleRemove)
	u.Send(key("esc"))
	u.Send(key("esc"))
	u.waitFor(t, tabDownloading+" 3")
	m := u.quit(t)
	if m.add.open || m.filter.on || !slices.Contains(d.called(), "list 1 old.pdf") {
		t.Fatalf("form open %v, filter %v, calls %q", m.add.open, m.filter.on, d.called())
	}
}

// The pinned view has no field; / opens a fresh one that searches.
func TestFilterAfterPinSearches(t *testing.T) {
	d := oldDupDaemon(map[string]*store.Job{"old.pdf": job(9, "old.pdf", store.Done, daemon.ActRemove)})
	u := pressShowIt(t, d)
	u.waitFor(t, "#9 old.pdf")
	u.Send(key("/"))
	typeText(u, "ubu")
	u.waitFor(t, `Results for "ubu" (1)`)
	m := u.quit(t)
	if m.filter.pinned != "" || !slices.Contains(d.called(), "search ubu 200 0") {
		t.Fatalf("pinned %q, calls %q", m.filter.pinned, d.called())
	}
}

func TestShowItGoneEntirely(t *testing.T) {
	u := pressShowIt(t, oldDupDaemon(nil))
	u.waitFor(t, "#9 is no longer in the list")
	if m := u.quit(t); m.filter.on {
		t.Fatal("a gone job opened the pinned view")
	}
}
