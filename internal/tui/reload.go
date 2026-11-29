package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
)

// settingsMsg carries settings re-read after the daemon said they changed.
type settingsMsg struct {
	seq int // the reload it answers; an older one is dropped
	s   *config.Settings
	err error
}

// reload re-reads the settings. It never writes one: a write would
// publish another change.
func (m *Model) reload() tea.Cmd {
	if m.o.Reload == nil || m.d == nil {
		return nil
	}
	m.reloadSeq++
	d, reload, seq := m.d, m.o.Reload, m.reloadSeq
	return m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		s, err := reload(ctx, d)
		return settingsMsg{seq, s, err}
	})
}

// applySettings swaps in re-read settings; a failed read keeps the old ones.
func (m Model) applySettings(msg settingsMsg) (Model, tea.Cmd) {
	if msg.seq < m.reloadSeq {
		return m, nil // a newer reload is on its way
	}
	if msg.err != nil {
		return m, m.showToast(toast{text: fmt.Sprintf(fmtReloadFailed, msg.err), bad: true})
	}
	old := m.o.Settings
	m.o.Settings = msg.s
	m.theme = m.newTheme()
	was := m.keyProblems
	m.keys, m.keyProblems = keymap(msg.s)
	var cmds []tea.Cmd
	if !slices.Equal(was, m.keyProblems) { // the same ones toasted already
		cmds = append(cmds, m.keysToast())
	}
	if old.History.ListLimit != msg.s.History.ListLimit && m.d != nil {
		cmds = append(cmds, m.refetch())
	}
	return m, tea.Batch(cmds...)
}

// keyProblemsMsg shows what is wrong with the [keys] bindings.
type keyProblemsMsg struct{ text string }

func (m Model) keysToast() tea.Cmd {
	if len(m.keyProblems) == 0 {
		return nil
	}
	text := strings.Join(m.keyProblems, "; ")
	return func() tea.Msg { return keyProblemsMsg{text} }
}

// newTheme is the theme ui.glyphs asks for, with auto resolved, or ASCII
// on a dumb terminal.
func (m Model) newTheme() Theme {
	if m.dumb {
		return NewTheme("ascii")
	}
	return NewTheme(glyphSet(m.o.Settings.UI.Glyphs, m.o.NerdFont))
}
