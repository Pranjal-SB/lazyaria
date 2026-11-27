package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
)

// configOnly answers ConfigList; the TUI's reload calls nothing else.
type configOnly struct {
	tui.Daemon
	es []ipc.ConfigEntry
}

func (c configOnly) ConfigList(context.Context) ([]ipc.ConfigEntry, error) { return c.es, nil }

func TestReloadUsesLocalPlusOverrides(t *testing.T) {
	p := isolate(t)
	if err := os.MkdirAll(filepath.Dir(p.ConfigFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ConfigFile, []byte("[ui]\nunits = \"si\"\nmouse = \"off\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := configOnly{es: []ipc.ConfigEntry{
		{Key: "ui.glyphs", Value: "ascii", Source: "override"},
		{Key: "ui.user_agent_typo", Value: "x", Source: "override"},
		{Key: "keys.quit", Value: []any{"Q", "ctrl+q"}, Source: "override"},
		{Key: "ui.open_folder_command", Value: "", Source: "override"},
		{Key: "ui.mouse", Value: "cell", Source: "file"}, // the daemon's file is not the TUI's
	}}
	s, err := reloader(append(os.Environ(), "LAZYARIA_UI_TOAST_SECONDS=9"))(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if s.UI.Units != "si" || s.UI.Mouse != "off" || s.UI.ToastSeconds != 9 {
		t.Errorf("local layers lost: units %q mouse %q toast %d", s.UI.Units, s.UI.Mouse, s.UI.ToastSeconds)
	}
	if s.UI.Glyphs != "ascii" || !slices.Equal(s.Keys["quit"], []string{"Q", "ctrl+q"}) || s.UI.OpenFolderCommand != "" {
		t.Errorf("overrides not applied: glyphs %q quit %q open folder %q", s.UI.Glyphs, s.Keys["quit"], s.UI.OpenFolderCommand)
	}
}
