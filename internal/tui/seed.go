package tui

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// openSeedLimits asks for j's seeding ratio and minutes, when the daemon
// allows it. The fields start with what the job has.
func (m Model) openSeedLimits(j *store.Job) Model {
	if !allows(j, daemon.ActSeedLimits) {
		return m
	}
	fields := []form.Field{
		form.NewField(labelSeedRatio, j.Options["seed-ratio"], "", m.theme.muted),
		form.NewField(labelSeedMinutes, j.Options["seed-time"], "", m.theme.muted),
	}
	p := newPrompt(actSeedLimits, fmt.Sprintf(fmtSeedTitle, j.Num, j.Name), j.ID, fields, []string{btnSetSeed, btnCancel})
	p.note, p.subject = textSeedHint, fmt.Sprintf(fmtSubjectJob, j.Num)
	m.openPrompt(p)
	return m
}

// submitSeed sets the limits typed in the prompt. A field left as it was
// is not sent. What does not parse makes no call.
func (m *Model) submitSeed() tea.Cmd {
	j := m.jobByID(m.prompt.jobID)
	var was [2]string
	if j != nil {
		was = [2]string{j.Options["seed-ratio"], j.Options["seed-time"]}
	}
	v := m.prompt.values()
	var ratio *float64
	var minutes *int
	if v[0] != was[0] {
		r := 0.0 // an emptied field means no ratio target
		if v[0] != "" {
			var err error
			if r, err = strconv.ParseFloat(v[0], 64); err != nil || r < 0 {
				m.prompt.err = fmt.Sprintf(fmtSeedBadRatio, v[0])
				return nil
			}
		}
		ratio = &r
	}
	if v[1] != was[1] {
		n := 0
		if v[1] != "" {
			var err error
			if n, err = strconv.Atoi(v[1]); err != nil || n < 0 {
				m.prompt.err = fmt.Sprintf(fmtSeedBadMinutes, v[1])
				return nil
			}
		}
		minutes = &n
	}
	id, subject := m.prompt.jobID, m.prompt.subject
	return m.promptCall(func(ctx context.Context, d Daemon) (string, error) {
		if ratio == nil && minutes == nil {
			return fmt.Sprintf(fmtSeedSet, subject), nil
		}
		if err := d.SetSeedLimits(ctx, []string{id}, ratio, minutes); err != nil {
			return "", err
		}
		return fmt.Sprintf(fmtSeedSet, subject), nil
	})
}

// seedText says a torrent's seeding limits in words, "" when unknown.
func seedText(opts map[string]string) string {
	t, ok := opts["seed-time"]
	if !ok {
		return ""
	}
	if n, err := strconv.Atoi(t); err != nil || n <= 0 {
		return textNoSeeding
	}
	if r := opts["seed-ratio"]; r != "" {
		if f, err := strconv.ParseFloat(r, 64); err == nil && f > 0 {
			return fmt.Sprintf(fmtSeedBoth, t, r)
		}
	}
	return fmt.Sprintf(fmtSeedMinutes, t)
}

// firstLastOn says whether j downloads its first and last pieces first.
func firstLastOn(j *store.Job) bool { return j.Options["bt-prioritize-piece"] != "" }

// toggleFirstLast flips first and last pieces first for j, when the daemon
// allows it.
func (m Model) toggleFirstLast(j *store.Job) tea.Cmd {
	if !allows(j, daemon.ActFirstLast) {
		return nil
	}
	id, on, subject := j.ID, !firstLastOn(j), fmt.Sprintf(fmtSubjectJob, j.Num)
	note := fmt.Sprintf(fmtFirstLastOff, subject)
	if on {
		note = fmt.Sprintf(fmtFirstLastOn, subject)
	}
	return m.call(note, func(ctx context.Context, d Daemon) error { return d.SetFirstLast(ctx, []string{id}, on) })
}
