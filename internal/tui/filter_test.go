package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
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
	m = update(m, searchMsg{conn: m.gen, gen: m.filter.gen - 1, query: "u", jobs: []*store.Job{job(1, "u.iso", store.Done)}})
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
	m = update(m, searchMsg{conn: m.gen, gen: m.filter.gen, query: "u", jobs: []*store.Job{job(1, "u.iso", store.Done)}})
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
	m = update(m, searchMsg{conn: m.gen, gen: m.filter.gen, query: "u", jobs: []*store.Job{r}},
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

func TestFilterGolden(t *testing.T) {
	tc := goldenCase{name: "filter_120x32_ansi", w: 120, h: 32, d: sampleDaemon(), profile: colorprofile.ANSI,
		keys: []tea.Msg{key("/"), key("u"), key("b"), key("u")}, wait: `Results for "ubu"`}
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}
