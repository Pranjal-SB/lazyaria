package tui

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// schemaEntries is what the daemon's config.list sends with every
// setting at its default, decoded the way the client decodes it.
func schemaEntries(t *testing.T) []ipc.ConfigEntry {
	t.Helper()
	var es []ipc.ConfigEntry
	for _, e := range config.Schema() {
		es = append(es, ipc.ConfigEntry{Key: e.Key, Value: e.Value, Source: e.Source.String(), Live: e.Live, Help: e.Help, Enum: e.Enum})
	}
	es = append(es, ipc.ConfigEntry{Key: "keys.quit", Value: []string{"Q"}, Source: "file", Live: true},
		ipc.ConfigEntry{Key: "theme.accent", Value: "#ff0000", Source: "file", Live: true})
	b, err := json.Marshal(es)
	if err != nil {
		t.Fatal(err)
	}
	es = nil
	if err := json.Unmarshal(b, &es); err != nil {
		t.Fatal(err)
	}
	return es
}

// setEntry changes one entry in the fake's config list.
func setEntry(d *fakeDaemon, key string, value any, source string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.config {
		if d.config[i].Key == key {
			d.config[i].Value, d.config[i].Source = value, source
		}
	}
}

func settingsDaemon(t *testing.T) *fakeDaemon {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	d.config = schemaEntries(t)
	return d
}

// shortDaemon serves the download and interface settings only, so tests
// reach a row in few key presses (each costs a frame).
func shortDaemon(t *testing.T) *fakeDaemon {
	d := settingsDaemon(t)
	d.config = slices.DeleteFunc(d.config, func(e ipc.ConfigEntry) bool {
		sec := settingSection(e.Key)
		return sec != "downloads" && sec != "ui" && sec != "keys" && sec != "theme"
	})
	return d
}

// openSettings starts the TUI and opens the settings screen on key.
func openSettings(t *testing.T, d *fakeDaemon, w, h int, to string) tui {
	t.Helper()
	u := startTUI(t, options(t, d), w, h)
	u.waitFor(t, textEngine)
	u.Send(key(","))
	u.waitFor(t, settingsLine(shownSettings(d.config)[0].Key))
	tab, row := rowOf(t, d, to)
	for range tab {
		u.Send(key("]"))
	}
	for range row {
		u.Send(key("j"))
	}
	u.waitFor(t, settingsLine(to))
	return u
}

// rowOf is the tab of key's section, and its row in that tab, counted
// from the first.
func rowOf(t *testing.T, d *fakeDaemon, key string) (tab, row int) {
	t.Helper()
	s := settingsScreen{entries: shownSettings(d.config)}
	for i, e := range s.entries {
		if e.Key == key {
			s.sel = i
			lo, _ := s.section()
			return s.tab(), i - lo
		}
	}
	t.Fatalf("%s is not shown", key)
	return 0, 0
}

// settingsLine is how the selected row starts.
func settingsLine(key string) string {
	_, name, _ := strings.Cut(key, ".")
	return unicodeGlyphs.sel + " " + name
}

func TestSettingsToggleCallsSet(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.paste_detection")
	u.Send(key("space"))
	waitCalls(t, d, "config list", "config set ui.paste_detection false")
	u.quit(t)
}

func TestSettingsEnumCycles(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.glyphs")
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set ui.glyphs unicode")
	u.Send(tea.KeyPressMsg{Code: tea.KeyLeft})
	waitCalls(t, d, "config list", "config set ui.glyphs unicode", "config set ui.glyphs auto") // steps back from the value just set
	u.quit(t)
}

func TestSettingsTextEditDaemonError(t *testing.T) {
	d := shortDaemon(t)
	d.fail = map[string]error{"ConfigSet": errors.New("ui.open_command: must not be empty")}
	u := openSettings(t, d, 120, 32, "ui.open_command")
	u.Send(key("enter"))
	u.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	u.Send(key("X"))
	u.Send(key("enter"))
	waitCalls(t, d, "config list", "config set ui.open_command xdg-opeX")
	u.waitFor(t, "must not be empty")
	// the typed value stays, so it can be fixed
	u.waitFor(t, "xdg-opeX")
	u.quit(t)
}

func TestSettingsResetOnlyOverride(t *testing.T) {
	d := shortDaemon(t)
	setEntry(d, "ui.units", "si", "file")
	setEntry(d, "ui.glyphs", "ascii", "override")
	u := openSettings(t, d, 120, 32, "ui.mouse")
	u.Send(tea.KeyPressMsg{Code: tea.KeyBackspace}) // a default
	for range 3 {
		u.Send(key("j"))
	}
	u.waitFor(t, settingsLine("ui.units"))
	u.Send(tea.KeyPressMsg{Code: tea.KeyBackspace}) // from the file
	u.Send(key("k"))
	u.waitFor(t, settingsLine("ui.glyphs"))
	u.Send(tea.KeyPressMsg{Code: tea.KeyBackspace}) // an override
	waitCalls(t, d, "config list", "config reset ui.glyphs")
	u.quit(t)
}

func TestSettingsRestartMark(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "downloads.dir")
	v := u.quit(t).View().Content
	lines := strings.Split(v, "\n")
	for _, l := range lines {
		if strings.Contains(l, settingsLine("downloads.dir")) && !strings.Contains(l, textRestartTag) {
			t.Fatalf("downloads.dir has no restart mark:\n%s", v)
		}
		if strings.Contains(l, " max_concurrent ") && strings.Contains(l, textRestartTag) {
			t.Fatalf("a live setting has the restart mark:\n%s", v)
		}
	}
}

// A folder or file that does not exist is refused on this machine; a
// remote daemon's paths are not checked here.
func TestSettingsPathProblem(t *testing.T) {
	dir := t.TempDir()
	s := settingsScreen{local: true}
	for _, tc := range []struct {
		key, v string
		bad    bool
	}{
		{"downloads.dir", dir, false},
		{"downloads.dir", filepath.Join(dir, "missing"), true},
		{"downloads.dir", "", false},
		{"network.ca_certificate", dir, true},
		{"network.ca_certificate", filepath.Join(dir, "missing.pem"), true},
		{"engine.aria2c_path", "no-such-program-here", true},
		{"ui.open_command", "no-such-program-here", false},
	} {
		if got := s.pathProblem(tc.key, tc.v) != ""; got != tc.bad {
			t.Errorf("%s %q: refused %v, want %v", tc.key, tc.v, got, tc.bad)
		}
	}
	if (settingsScreen{}).pathProblem("downloads.dir", filepath.Join(dir, "missing")) != "" {
		t.Error("a remote daemon's folder was checked here")
	}
}

func TestSettingsSkipsKeyAndThemeRows(t *testing.T) {
	for _, e := range shownSettings(schemaEntries(t)) {
		if strings.HasPrefix(e.Key, "keys.") || strings.HasPrefix(e.Key, "theme.") || e.Key == "version" {
			t.Errorf("%s is shown", e.Key)
		}
	}
	if !strings.Contains(fmtSettingsKeysNote, "config edit") {
		t.Fatal("the footer does not say where keys and colours are edited")
	}
}

func TestSettingsRefreshOnConfigChanged(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.toast_seconds")
	setEntry(d, "ui.toast_seconds", float64(9), "override")
	configChanged(d)
	waitFor(t, "a second config list", func() bool {
		n := 0
		for _, c := range d.called() {
			if c == "config list" {
				n++
			}
		}
		return n == 2
	})
	u.waitFor(t, "override")
	u.quit(t)
}

func TestSettingsGolden(t *testing.T) {
	d := func() *fakeDaemon {
		d := settingsDaemon(t)
		setEntry(d, "downloads.dir", "/home/me/Downloads", "override")
		setEntry(d, "downloads.max_concurrent", float64(3), "file")
		return d
	}
	down := []tea.Msg{key(",")}
	for _, tc := range []goldenCase{
		{name: "settings_120x32_ansi", w: 120, h: 32, d: d(), keys: down, wait: "max_concurrent"},
		{name: "settings_80x24_ansi", w: 80, h: 24, d: d(), keys: down, wait: "max_concurrent"},
	} {
		tc.profile = colorprofile.ANSI
		t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
	}
}

func TestSettingsEscCloses(t *testing.T) {
	d := shortDaemon(t)
	u := openSettings(t, d, 120, 32, "ui.mouse")
	u.Send(key("esc"))
	u.waitFor(t, "a.iso")
	if m := u.quit(t); m.set.open {
		t.Fatal("esc left the settings open")
	}
}
