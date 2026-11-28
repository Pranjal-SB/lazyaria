package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

const testChangelog = `# Changelog

## [Unreleased]

- work in progress

## [0.1.0] - 2026-11-01

### Added

- the first release
`

// updateModel is a 120x32 model of version 0.1.0 whose daemon reports u.
func updateModel(t *testing.T, u ipc.Update, glyphs string) Model {
	o := options(t)
	o.Version, o.Changelog = "0.1.0", testChangelog
	o.Notes = func(_ context.Context, v string) (string, error) {
		return "notes for " + v + "\x1b[2J\r\n- faster", nil
	}
	o.Settings.UI.Glyphs = glyphs
	m := New(o)
	m.w, m.h = 120, 32
	m.status.Update = u
	return m
}

func footerText(m Model) string {
	s, _ := m.footer(m.layout())
	return ansi.Strip(s)
}

func TestUpdateNotice(t *testing.T) {
	avail := ipc.Update{Latest: "0.2.0", Available: true}
	for _, tc := range []struct {
		name    string
		u       ipc.Update
		glyphs  string
		version string
		want    string
	}{
		{"available", avail, "unicode", "", "↑ v0.2.0 available · n what's new"},
		{"ascii", avail, "ascii", "", "^ v0.2.0 available - n what's new"},
		{"installed meanwhile", ipc.Update{Installed: "0.2.0"}, "unicode", "", "updated to v0.2.0 · n what's new"},
		{"dev build", avail, "unicode", "dev", ""},
		{"not newer", ipc.Update{Latest: "0.1.0", Available: true}, "unicode", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := updateModel(t, tc.u, tc.glyphs)
			if tc.version != "" {
				m.o.Version = tc.version
			}
			if got := m.updateNotice(); got != tc.want {
				t.Fatalf("notice %q, want %q", got, tc.want)
			}
			if tc.want == "" {
				return
			}
			f := footerText(m)
			if i, j := strings.Index(f, tc.want), strings.Index(f, "a add"); i < 0 || j < i || strings.TrimSpace(f[i+len(tc.want):j]) != "" {
				t.Fatalf("notice is not at the right, before the keys: %q", f)
			}
			if strings.Contains(tc.glyphs, "ascii") && strings.ContainsAny(f, "↑·") {
				t.Fatalf("non-ASCII glyph in ASCII mode: %q", f)
			}
		})
	}
}

func TestUpdatedNoticeShowsOnce(t *testing.T) {
	m := updateModel(t, ipc.Update{}, "unicode")
	m.o.UpdatedTo = "0.1.0"
	if got := m.updateNotice(); got != "updated to v0.1.0 · n what's new" {
		t.Fatalf("notice %q", got)
	}
	m, _ = m.update(key("n"))
	m, _ = m.update(key("esc"))
	if got := m.updateNotice(); got != "" {
		t.Fatalf("notice %q after the screen was seen", got)
	}
}

// A binding that takes n leaves What's new no key; the notice names none.
func TestUpdatedNoticeWithoutKey(t *testing.T) {
	m := updateModel(t, ipc.Update{}, "unicode")
	m.o.UpdatedTo = "0.1.0"
	s := *m.o.Settings
	s.Keys = map[string][]string{"help": {"n"}}
	m.keys, _ = keymap(&s)
	if got := m.updateNotice(); got != "updated to v0.1.0" {
		t.Fatalf("notice %q", got)
	}
}

func TestWhatsNewScreen(t *testing.T) {
	m := updateModel(t, ipc.Update{Latest: "0.2.0", Available: true, Command: "brew upgrade lazyaria"}, "unicode")
	m, cmd := m.update(key("n"))
	if cmd == nil || !m.upd.open {
		t.Fatal("n did not open the screen and fetch the notes")
	}
	if body := ansi.Strip(m.overlay(m.layout()).body); !strings.Contains(body, textLoadingNotes) {
		t.Fatalf("no loading line:\n%s", body)
	}
	m, _ = m.update(cmd())
	body := ansi.Strip(m.overlay(m.layout()).body)
	for _, want := range []string{"lazyaria 0.2.0, newer", "notes for 0.2.0", "- faster", "To update: brew upgrade lazyaria", "lazyaria 0.1.0", "the first release"} {
		if !strings.Contains(body, want) {
			t.Errorf("screen lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(m.overlay(m.layout()).body, "\x1b[2J") || strings.Contains(body, "work in progress") {
		t.Errorf("escape codes or another version's notes on screen:\n%s", body)
	}
	if _, cmd := m.update(key("n")); cmd != nil {
		t.Error("closing fetched again")
	}
	m, _ = m.update(key("n"))
	if m.upd.open {
		t.Fatal("n did not close the screen")
	}
	if _, cmd := m.update(key("n")); cmd != nil {
		t.Error("the notes were fetched twice")
	}
}

func TestUpdateEvents(t *testing.T) {
	m := updateModel(t, ipc.Update{}, "unicode")
	m, _ = m.update(eventMsg{gen: m.gen, ev: daemon.Event{Type: "update.available", Data: map[string]any{"latest": "0.3.0", "notes_url": "u"}}})
	if got := m.updateNotice(); !strings.Contains(got, "v0.3.0 available") {
		t.Fatalf("after update.available: %q", got)
	}
	m, _ = m.update(eventMsg{gen: m.gen, ev: daemon.Event{Type: "update.installed", Data: map[string]any{"installed": "0.3.0"}}})
	if got := m.updateNotice(); !strings.HasPrefix(got, "updated to v0.3.0") {
		t.Fatalf("after update.installed: %q", got)
	}
}

func TestChangelogSection(t *testing.T) {
	if got := changelogSection(testChangelog, "0.1.0"); got != "### Added\n\n- the first release" {
		t.Errorf("0.1.0: %q", got)
	}
	if got := changelogSection(testChangelog, "dev"); got != "- work in progress" {
		t.Errorf("dev: %q", got)
	}
	if got := changelogSection(testChangelog, "9.9.9"); got != "" {
		t.Errorf("missing version: %q", got)
	}
}
