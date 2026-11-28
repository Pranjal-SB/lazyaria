package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// globalLimitsMsg carries the settings the global limit prompt starts from.
type globalLimitsMsg struct {
	entries []ipc.ConfigEntry
	err     error
}

// askGlobalLimits fetches the global limits; the prompt opens with them.
func (m Model) askGlobalLimits() tea.Cmd {
	d := m.d
	return m.cmd(func() tea.Msg {
		if d == nil {
			return globalLimitsMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		es, err := d.ConfigList(ctx)
		return globalLimitsMsg{es, err}
	})
}

func (m Model) gotGlobalLimits(msg globalLimitsMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	}
	if m.remove.open() || m.add.open || m.prompt.open() || m.menu.open() || m.help {
		return m, nil // something else opened meanwhile
	}
	vals := map[string]string{}
	for _, e := range msg.entries {
		vals[e.Key] = sizeValue(fmt.Sprint(e.Value))
	}
	return m.openLimit(actGlobalLimit, titleGlobalLimit, "", subjectAll, vals["limits.global_down"], vals["limits.global_up"]), nil
}

// sizeValue is a size setting as the field shows it: "" for no limit.
func sizeValue(s string) string {
	n, err := config.ParseSize(s)
	switch {
	case err != nil:
		return s
	case n == 0:
		return ""
	}
	return config.FormatSize(n)
}

// openJobLimit asks for j's limits, when the daemon allows one.
func (m Model) openJobLimit(j *store.Job) Model {
	if !allows(j, daemon.ActLimit) {
		return m
	}
	return m.openLimit(actLimit, fmt.Sprintf(fmtLimitTitle, j.Num, j.Name), j.ID, fmt.Sprintf(fmtSubjectJob, j.Num),
		sizeValue(config.FormatSize(j.LimitDown)), sizeValue(config.FormatSize(j.LimitUp)))
}

func (m Model) openLimit(act, title, jobID, subject, down, up string) Model {
	fields := []form.Field{
		form.NewField(labelLimitDown, down, "", m.theme.muted),
		form.NewField(labelLimitUp, up, "", m.theme.muted),
	}
	p := newPrompt(act, title, jobID, fields, []string{btnSetLimit, btnCancel})
	p.note, p.subject = textLimitHint, subject
	m.openPrompt(p)
	return m
}

// submitLimit sets the limits typed in the prompt: on the captured job,
// or on all downloads when it has none. What does not parse makes no call.
func (m *Model) submitLimit() tea.Cmd {
	var n [2]int64
	for i, v := range m.prompt.values() {
		if v == "" {
			continue
		}
		var err error
		if n[i], err = config.ParseSize(v); err != nil {
			m.prompt.err = err.Error()
			return nil
		}
	}
	id, subject := m.prompt.jobID, m.prompt.subject
	return m.promptCall(func(ctx context.Context, d Daemon) (string, error) {
		if err := d.SetLimit(ctx, id, n[0], n[1]); err != nil {
			return "", err
		}
		if s := limitText(n[0], n[1]); s != "" {
			return fmt.Sprintf(fmtLimited, subject, s), nil
		}
		return fmt.Sprintf(fmtUnlimited, subject), nil
	})
}

// limitText says a pair of limits in words, "" for none. Limits are
// typed in 1024 steps (2M), so they are shown that way too, whatever
// ui.units says.
func limitText(down, up int64) string {
	d := fmt.Sprintf(fmtLimitDown, textutil.Bytes(down, false))
	u := fmt.Sprintf(fmtLimitUp, textutil.Bytes(up, false))
	switch {
	case down > 0 && up > 0:
		return fmt.Sprintf(fmtLimitBoth, d, u)
	case down > 0:
		return d
	case up > 0:
		return u
	}
	return ""
}
