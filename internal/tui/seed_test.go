package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func torrentJob(num int64, name string, opts map[string]string) *store.Job {
	j := job(num, name, store.Active, daemon.ActPause, daemon.ActRemove, daemon.ActSeedLimits)
	j.Kind, j.Options = "torrent", opts
	return j
}

func TestSeedPromptPrefilled(t *testing.T) {
	d := newFakeDaemon(torrentJob(5, "t.iso", map[string]string{"seed-ratio": "1.5", "seed-time": "30"}))
	m := press(t, connectedModel(t, 90, 30, d), key("s"))
	if !m.prompt.open() || !strings.HasPrefix(m.prompt.title, "Seeding limits of #5") {
		t.Fatalf("s opened %+v", m.prompt)
	}
	if v := m.prompt.values(); !slices.Equal(v, []string{"1.5", "30"}) {
		t.Fatalf("prefilled %q", v)
	}
}

func TestSeedSendsOnlyChangedField(t *testing.T) {
	d := newFakeDaemon(torrentJob(5, "t.iso", map[string]string{"seed-ratio": "1.5", "seed-time": "30"}))
	m := press(t, connectedModel(t, 90, 30, d), key("s"))
	m.prompt.fields[1].SetValue("45")
	m = submit(t, m)
	waitCalls(t, d, "seed t.iso nil 45")
	if m.toast.text != "#5: seeding limits set" {
		t.Fatalf("toast %q", m.toast.text)
	}
}

func TestSeedBadRatioNoCall(t *testing.T) {
	d := newFakeDaemon(torrentJob(5, "t.iso", map[string]string{"seed-ratio": "1.5", "seed-time": "30"}))
	m := press(t, connectedModel(t, 90, 30, d), key("s"))
	m.prompt.fields[0].SetValue("abc")
	m = submit(t, m)
	if !m.prompt.open() || m.prompt.err == "" {
		t.Fatalf("prompt open %v, error %q", m.prompt.open(), m.prompt.err)
	}
	noCalls(t, d)
}

func TestSeedNotOnHTTPRow(t *testing.T) {
	d := newFakeDaemon(limitJob(1, "a.iso"))
	m := press(t, connectedModel(t, 90, 30, d), key("s"))
	if m.prompt.open() {
		t.Fatal("s opened a prompt on an http row")
	}
	noCalls(t, d)
}

func TestSeedInMenu(t *testing.T) {
	m := sampleModel(t, 120, 32)
	j := torrentJob(9, "t.iso", nil)
	items := m.menuItems(j)
	i := slices.IndexFunc(items, func(it menuItem) bool { return it.label == menuSeedLimits })
	if i < 0 || items[i].key != "s" {
		t.Fatalf("menu %v", items)
	}
}

func TestDetailsSeedLine(t *testing.T) {
	th := NewTheme("unicode")
	for opts, want := range map[string]string{
		"30 1.5": "seeds for 30 min or to ratio 1.5",
		"30 0":   "seeds for 30 min",
		"0 1.5":  textNoSeeding,
	} {
		f := strings.Fields(opts)
		j := torrentJob(5, "t.iso", map[string]string{"seed-time": f[0], "seed-ratio": f[1]})
		if s := renderDetails(th, daemon.Details{Job: j}, detailOpts{width: 60}); !strings.Contains(s, want) {
			t.Errorf("%s: details lack %q:\n%s", opts, want, s)
		}
	}
	h := limitJob(1, "a.iso")
	h.Options = map[string]string{"seed-time": "30"}
	if s := renderDetails(th, daemon.Details{Job: h}, detailOpts{width: 60}); strings.Contains(s, "seeds for") {
		t.Fatalf("an http job shows seeding:\n%s", s)
	}
}

func TestFirstLastToggle(t *testing.T) {
	off := torrentJob(5, "t.iso", map[string]string{"seed-time": "30"})
	off.Actions = append(off.Actions, daemon.ActFirstLast)
	on := torrentJob(6, "u.iso", map[string]string{"bt-prioritize-piece": "head,tail"})
	on.Actions = append(on.Actions, daemon.ActFirstLast)
	d := newFakeDaemon(off, on)
	m := connectedModel(t, 90, 30, d)

	m = press(t, m, key("f"))
	waitCalls(t, d, "firstlast t.iso true")
	if want := fmt.Sprintf(fmtFirstLastOn, "#5"); m.toast.text != want {
		t.Fatalf("toast %q, want %q", m.toast.text, want)
	}

	m = press(t, m, key("j"))
	m = press(t, m, key("f"))
	waitCalls(t, d, "firstlast t.iso true", "firstlast u.iso false")
	if want := fmt.Sprintf(fmtFirstLastOff, "#6"); m.toast.text != want {
		t.Fatalf("toast %q, want %q", m.toast.text, want)
	}

	for _, tc := range []struct {
		j    *store.Job
		want string
	}{{off, menuFirstLastOn}, {on, menuFirstLastOff}} {
		items := m.menuItems(tc.j)
		i := slices.IndexFunc(items, func(it menuItem) bool { return it.action == actFirstLast })
		if i < 0 || items[i].label != tc.want || items[i].key != "f" {
			t.Errorf("menu %v, want %q", items, tc.want)
		}
	}
}

func TestFirstLastNotOnHTTPRow(t *testing.T) {
	d := newFakeDaemon(limitJob(1, "a.iso"))
	press(t, connectedModel(t, 90, 30, d), key("f"))
	noCalls(t, d)
}

func TestDetailsFirstLastLine(t *testing.T) {
	th := NewTheme("unicode")
	on := torrentJob(5, "t.iso", map[string]string{"bt-prioritize-piece": "head,tail"})
	if s := renderDetails(th, daemon.Details{Job: on}, detailOpts{width: 60}); !strings.Contains(s, textFirstLast) {
		t.Fatalf("details lack %q:\n%s", textFirstLast, s)
	}
	off := torrentJob(5, "t.iso", nil)
	if s := renderDetails(th, daemon.Details{Job: off}, detailOpts{width: 60}); strings.Contains(s, textFirstLast) {
		t.Fatalf("details show it when off:\n%s", s)
	}
}
