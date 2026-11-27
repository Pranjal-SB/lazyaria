package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
)

// settingsMsg carries settings re-read after the daemon said they changed.
type settingsMsg struct {
	s   *config.Settings
	err error
}

// reload re-reads the settings. It never writes one: a write would
// publish another change.
func (m Model) reload() tea.Cmd {
	if m.o.Reload == nil || m.d == nil {
		return nil
	}
	d, reload := m.d, m.o.Reload
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		s, err := reload(ctx, d)
		return settingsMsg{s, err}
	})
}

// applySettings swaps in re-read settings; a failed read keeps the old ones.
func (m Model) applySettings(msg settingsMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.showToast(toast{text: fmt.Sprintf(fmtReloadFailed, msg.err), bad: true})
	}
	old := m.o.Settings
	m.o.Settings = msg.s
	m.theme = m.newTheme()
	if old.History.ListLimit != msg.s.History.ListLimit && m.d != nil {
		return m, m.refetch()
	}
	return m, nil
}

// newTheme is the theme ui.glyphs asks for, or ASCII on a dumb terminal.
func (m Model) newTheme() Theme {
	if m.dumb {
		return NewTheme("ascii")
	}
	return NewTheme(m.o.Settings.UI.Glyphs)
}
