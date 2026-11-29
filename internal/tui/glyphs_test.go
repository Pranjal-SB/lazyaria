package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestHasNerdFont(t *testing.T) {
	for _, tc := range []struct {
		families string
		want     bool
	}{
		{"JetBrainsMono Nerd Font,JetBrainsMono NF\nDejaVu Sans\n", true},
		{"Symbols Nerd Font Mono\n", true},
		{"CaskaydiaCove NFM\n", true},
		{"Hack NFP,Hack Nerd Font Propo\n", true},
		{"FiraCode nerd font\n", true},
		{"DejaVu Sans\nNoto Sans Mono\nNFL Display\n", false},
		{"", false},
	} {
		if got := hasNerdFont(tc.families); got != tc.want {
			t.Errorf("hasNerdFont(%q) = %v, want %v", tc.families, got, tc.want)
		}
	}
}

// Over SSH the fonts here say nothing about the terminal, so they are
// not even looked up.
func TestNerdFontOnlyLocal(t *testing.T) {
	nerd := func() string { return "JetBrainsMono Nerd Font\n" }
	local := func(string) string { return "" }
	if !nerdFontLocal(local, nerd) {
		t.Fatal("a local session with a Nerd Font found none")
	}
	if nerdFontLocal(local, func() string { return "DejaVu Sans\n" }) {
		t.Fatal("found a Nerd Font in DejaVu Sans")
	}
	for _, k := range sshVars {
		ssh := func(v string) string {
			if v == k {
				return "10.0.0.1 22"
			}
			return ""
		}
		asked := false
		if nerdFontLocal(ssh, func() string { asked = true; return nerd() }) || asked {
			t.Errorf("with %s set: auto found a Nerd Font (looked: %v)", k, asked)
		}
	}
}

// A missing fc-list finds no fonts, quickly.
func TestFCListMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if got := fcList(); got != "" {
		t.Fatalf("fc-list off PATH gave %q", got)
	}
	bin := t.TempDir()
	script := filepath.Join(bin, "fc-list")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if got := fcList(); got != "" {
		t.Fatalf("a hung fc-list gave %q", got)
	}
}

func TestGlyphSet(t *testing.T) {
	yes, no := func() bool { return true }, func() bool { return false }
	for _, tc := range []struct {
		setting string
		nerd    func() bool
		want    string
	}{
		{"auto", yes, "nerd"},
		{"auto", no, "unicode"},
		{"auto", nil, "unicode"},
		{"unicode", yes, "unicode"},
		{"ascii", yes, "ascii"},
		{"nerd", no, "nerd"},
	} {
		if got := glyphSet(tc.setting, tc.nerd); got != tc.want {
			t.Errorf("glyphSet(%s) = %s, want %s", tc.setting, got, tc.want)
		}
	}
	s, _, _, err := config.Load("", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.UI.Glyphs != "auto" {
		t.Fatalf("ui.glyphs defaults to %s", s.UI.Glyphs)
	}
}

// auto is resolved at start and again on a settings reload; a dumb
// terminal still gets ASCII.
func TestAutoGlyphsResolved(t *testing.T) {
	nerdIcon, uniIcon := nerdGlyphs.icon(store.Done), unicodeGlyphs.icon(store.Done)
	found := true
	o := options(t)
	o.Settings.UI.Glyphs = "auto"
	o.NerdFont = func() bool { return found }
	m := New(o)
	if got := m.theme.G.icon(store.Done); got != nerdIcon {
		t.Fatalf("auto with a Nerd Font draws %q", got)
	}
	found = false
	s := *o.Settings
	m, _ = m.applySettings(settingsMsg{s: &s})
	if got := m.theme.G.icon(store.Done); got != uniIcon {
		t.Fatalf("auto after the font went draws %q", got)
	}
	found = true
	m = update(m, tea.EnvMsg{"TERM=dumb"})
	if got := m.theme.G.sel; got != asciiGlyphs.sel {
		t.Fatalf("auto on a dumb terminal draws %q", got)
	}
}
