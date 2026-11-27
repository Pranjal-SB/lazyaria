package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// openRefresh asks for a new link for j, when the daemon allows one.
func (m Model) openRefresh(j *store.Job) Model {
	if !allows(j, daemon.ActRefresh) {
		return m
	}
	f := form.NewField(labelLink, "", placeNewLink, m.theme.muted)
	m.prompt = newPrompt(actRefresh, fmt.Sprintf(fmtRefreshTitle, j.Num, j.Name), j.ID, []form.Field{f}, []string{btnRefresh, btnCancel})
	m.prompt.setWidth(m.formFieldWidth())
	return m
}

// submitRefresh gives the captured job the link in the prompt.
func (m *Model) submitRefresh() tea.Cmd {
	link, id := m.prompt.values()[0], m.prompt.jobID
	if link == "" {
		m.prompt.err = textNoNewLink
		return nil
	}
	return m.promptCall(func(ctx context.Context, d Daemon) (string, error) {
		j, err := d.Refresh(ctx, id, link)
		if err != nil || j == nil {
			return "", err
		}
		return fmt.Sprintf(fmtRefreshed, j.Num, j.Name), nil // the name the new link gave
	})
}
