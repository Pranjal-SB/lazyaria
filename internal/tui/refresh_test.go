package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// connectedModel is a model at w by h that got d's snapshot.
func connectedModel(t *testing.T, w, h int, d *fakeDaemon) Model {
	t.Helper()
	var m tea.Model = New(options(t))
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = m.Update(connectedMsg{d: d, snap: d.snap})
	return m.(Model)
}

// typeText sends s as one key press per character.
func typeText(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return out
}

func expiredDaemon() *fakeDaemon {
	d := newFakeDaemon(job(17, "driver.zip", store.Error, daemon.ActResume, daemon.ActRemove, daemon.ActRefresh))
	d.snap.Summary = daemon.Summary{Attention: 1}
	return d
}

func TestRefreshFormCallsRefresh(t *testing.T) {
	d := expiredDaemon()
	d.refresh = func(id, uri string) (*store.Job, error) {
		return &store.Job{ID: id, Num: 17, Name: "driver-v2.zip", State: store.Queued}, nil
	}
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("4"))
	u.Send(key("r"))
	u.waitFor(t, "New link for #17 driver.zip")
	for _, k := range typeText("https://new.example/d.zip") {
		u.Send(k)
	}
	u.Send(key("enter"))
	waitCalls(t, d, "refresh driver.zip https://new.example/d.zip")
	u.waitFor(t, "Refreshed #17 driver-v2.zip") // the name from the reply
	if m := u.quit(t); m.prompt.open() {
		t.Fatal("the prompt stayed open after the refresh worked")
	}
}

func TestRefreshNotOfferedForTorrent(t *testing.T) {
	tor := job(1, "t.iso", store.Active, daemon.ActPause, daemon.ActRemove)
	tor.Kind = "torrent"
	m := update(connectedModel(t, 120, 32, newFakeDaemon(tor)), key("r"))
	if m.prompt.open() {
		t.Fatal("r opened a prompt for a torrent")
	}
	if hasHint(m.hints(), actRefresh) {
		t.Fatalf("a torrent offers %v", m.hints())
	}
}

func TestRefreshErrorInline(t *testing.T) {
	d := expiredDaemon()
	d.fail = map[string]error{"Refresh": errors.New("the new link is a different file")}
	u := startTUI(t, options(t, d), 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("4"))
	u.Send(key("r"))
	u.Send(tea.PasteMsg{Content: "https://new.example/other.zip"})
	u.Send(key("enter"))
	u.waitFor(t, "the new link is a different file")
	if m := u.quit(t); !m.prompt.open() || m.prompt.busy {
		t.Fatalf("after an error the prompt is open %v, busy %v; want open and ready", m.prompt.open(), m.prompt.busy)
	}
}

// The prompt acts on the job it was opened for, even when the list
// changes under it and another job slides under the selection.
func TestRefreshKeepsCapturedJob(t *testing.T) {
	a := job(1, "a.zip", store.Error, daemon.ActRefresh, daemon.ActRemove)
	b := job(2, "b.zip", store.Error, daemon.ActRefresh, daemon.ActRemove)
	d := newFakeDaemon(a, b)
	d.snap.Summary = daemon.Summary{Attention: 2}
	m := update(connectedModel(t, 90, 30, d), key("4"), key("r"))
	if !m.prompt.open() {
		t.Fatal("r opened no prompt")
	}
	queued := *a
	queued.State = store.Queued
	m = update(m, snapshotMsg{snap: daemon.Snapshot{Seq: 2, Jobs: []*store.Job{b, &queued}, Summary: daemon.Summary{Attention: 1, Waiting: 1}}})
	if m.selected().ID != "b.zip" {
		t.Fatalf("selected %s; the test needs b under the selection", m.selected().ID)
	}
	m = update(m, tea.PasteMsg{Content: "https://new.example/a.zip"})
	_, cmd := m.Update(key("enter"))
	if cmd == nil {
		t.Fatal("enter made no call")
	}
	cmd()
	waitCalls(t, d, "refresh a.zip https://new.example/a.zip")
}

// A reply to a prompt that was closed belongs to that prompt, not to a
// new one opened for the same job since.
func TestStalePromptReplyIgnored(t *testing.T) {
	d := expiredDaemon()
	d.fail = map[string]error{"Refresh": errors.New("the first link was wrong")}
	m := update(connectedModel(t, 90, 30, d), key("4"), key("r"), tea.PasteMsg{Content: "https://new.example/1.zip"})
	r, first := m.Update(key("enter"))
	m = update(r.(Model), key("esc"), key("r"), tea.PasteMsg{Content: "https://new.example/2.zip"})
	r, second := m.Update(key("enter"))
	m = r.(Model)
	if first == nil || second == nil || !m.prompt.busy {
		t.Fatal("the submits made no calls")
	}
	if m = update(m, first()); !m.prompt.busy || m.prompt.err != "" {
		t.Fatalf("the old reply reached the new prompt: busy %v, error %q", m.prompt.busy, m.prompt.err)
	}
	if !m.toast.bad {
		t.Fatalf("the old reply's error is not in a toast: %+v", m.toast)
	}
	if m = update(m, second()); m.prompt.busy || m.prompt.err == "" {
		t.Fatalf("the new reply: busy %v, error %q", m.prompt.busy, m.prompt.err)
	}
}

func TestRefreshPasteGoesToField(t *testing.T) {
	m := update(connectedModel(t, 120, 32, expiredDaemon()), key("4"), key("r"), tea.PasteMsg{Content: "https://new.example/d.zip"})
	if m.add.open {
		t.Fatal("a paste in the prompt opened the add form")
	}
	if v := m.prompt.values(); len(v) != 1 || v[0] != "https://new.example/d.zip" {
		t.Fatalf("the field holds %q", v)
	}
}

func TestRefreshGolden(t *testing.T) {
	tc := goldenCase{name: "refresh_120x32_ansi", w: 120, h: 32, d: sampleDaemon(), keys: []tea.Msg{key("r")}, profile: colorprofile.ANSI}
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}
