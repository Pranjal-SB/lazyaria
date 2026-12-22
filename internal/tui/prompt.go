package tui

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// prompt is a small dialog of text fields and a row of buttons. It acts
// on the job captured when it opened (jobID; "" for none), never on
// whatever is selected when it is submitted. The first button submits
// and the last one cancels.
type prompt struct {
	act     string // what submitting does: an act* name; "" while closed
	title   string
	note    string // a muted line under the fields
	subject string // who the toast says it acted on: "#16", "All downloads"
	fields  []form.Field
	buttons form.Buttons
	focus   int // the fields, then the buttons
	jobID   string
	seq     int    // numbers prompts, so a reply to a closed one is known
	err     string // what the daemon said about the last try
	busy    bool   // a submit is on its way
	// Like the remove dialog, a prompt opened by a click ignores clicks
	// on its buttons until the pointer leaves that cell.
	armed  bool
	openAt [2]int
}

// promptDoneMsg is how a prompt's submit went.
type promptDoneMsg struct {
	seq        int
	act, jobID string
	ok         string // the toast when it worked
	err        error
}

func newPrompt(act, title, jobID string, fields []form.Field, buttons []string) prompt {
	p := prompt{act: act, title: title, jobID: jobID, fields: fields, buttons: form.Buttons{Labels: buttons}, armed: true}
	p.setFocus(0)
	return p
}

func (p prompt) open() bool { return p.act != "" }

// openPrompt shows p, numbered after every prompt before it.
func (m *Model) openPrompt(p prompt) {
	m.promptSeq++
	p.seq = m.promptSeq
	p.setWidth(m.formFieldWidth())
	m.prompt = p
}

func (p *prompt) setFocus(i int) {
	n := len(p.fields) + len(p.buttons.Labels)
	p.focus = (i%n + n) % n
	for k := range p.fields {
		p.fields[k].Blur()
	}
	p.buttons.Focus = -1
	if p.focus < len(p.fields) {
		p.fields[p.focus].Focus()
	} else {
		p.buttons.Focus = p.focus - len(p.fields)
	}
}

func (p *prompt) setWidth(w int) {
	for i := range p.fields {
		p.fields[i].SetWidth(max(w, 1))
	}
}

// values are the fields' text, trimmed.
func (p prompt) values() []string {
	out := make([]string, len(p.fields))
	for i, f := range p.fields {
		out[i] = strings.TrimSpace(f.Value())
	}
	return out
}

// Update moves the focus, and sends other keys and pastes to the focused
// field. A paste with a button focused goes to the first field.
func (p prompt) Update(msg tea.Msg) (prompt, tea.Cmd) {
	if p.busy {
		return p, nil
	}
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "tab", "down":
			p.setFocus(p.focus + 1)
			return p, nil
		case "shift+tab", "up":
			p.setFocus(p.focus - 1)
			return p, nil
		case "left":
			if p.focus >= len(p.fields) {
				p.setFocus(p.focus - 1)
				return p, nil
			}
		case "right":
			if p.focus >= len(p.fields) {
				p.setFocus(p.focus + 1)
				return p, nil
			}
		}
	}
	if _, ok := msg.(tea.PasteMsg); ok && p.focus >= len(p.fields) {
		p.setFocus(0)
	}
	if p.focus >= len(p.fields) {
		return p, nil
	}
	var cmd tea.Cmd
	p.fields[p.focus], cmd = p.fields[p.focus].Update(msg)
	return p, cmd
}

// Hit-test ids of a prompt's parts, after layerModal.
func promptFieldID(i int) string  { return "field" + strconv.Itoa(i) }
func promptButtonID(i int) string { return "button" + strconv.Itoa(i) }

// promptKey handles a key while a prompt is open: esc closes it, enter
// submits, or cancels on the last button.
func (m Model) promptKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	p := &m.prompt
	switch k.String() {
	case "esc":
		m.prompt = prompt{}
		return m, nil
	case "enter":
		return m.promptPress(max(p.focus-len(p.fields), 0))
	}
	var cmd tea.Cmd
	m.prompt, cmd = m.prompt.Update(k)
	return m, cmd
}

// promptPress presses button i: the last one cancels, any other submits.
func (m Model) promptPress(i int) (Model, tea.Cmd) {
	p := &m.prompt
	if i == len(p.buttons.Labels)-1 {
		m.prompt = prompt{}
		return m, nil
	}
	if p.busy {
		return m, nil
	}
	cmd := m.submitPrompt()
	if cmd != nil {
		m.prompt.busy, m.prompt.err = true, ""
	}
	return m, cmd
}

// submitPrompt is the call the prompt's submit makes, or nil when what
// was typed is wrong; then it sets the prompt's error itself.
func (m *Model) submitPrompt() tea.Cmd {
	switch m.prompt.act {
	case actRefresh:
		return m.submitRefresh()
	case actLimit, actGlobalLimit:
		return m.submitLimit()
	case actSeedLimits:
		return m.submitSeed()
	}
	return nil
}

// promptCall runs the prompt's daemon call; do returns the toast for
// when it worked.
func (m Model) promptCall(do func(context.Context, Daemon) (string, error)) tea.Cmd {
	seq, act, id, d := m.prompt.seq, m.prompt.act, m.prompt.jobID, m.d
	return m.cmd(func() tea.Msg {
		if d == nil {
			return promptDoneMsg{seq: seq, act: act, jobID: id, err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		ok, err := do(ctx, d)
		return promptDoneMsg{seq: seq, act: act, jobID: id, ok: ok, err: err}
	})
}

// promptDone closes the prompt when its submit worked, else shows the
// daemon's message in it. A prompt closed meanwhile reports in a toast.
func (m Model) promptDone(msg promptDoneMsg) (Model, tea.Cmd) {
	p := &m.prompt
	if p.open() && p.seq == msg.seq && p.busy {
		p.busy = false
		if msg.err != nil {
			p.err = msg.err.Error()
			return m, nil
		}
		m.prompt = prompt{}
	}
	if msg.err != nil {
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	}
	return m, m.showToast(toast{text: msg.ok})
}

// promptClick focuses the field or presses the button under the pointer.
func (m Model) promptClick(id string) (Model, tea.Cmd) {
	p := &m.prompt
	for i := range p.fields {
		if id == promptFieldID(i) {
			p.setFocus(i)
		}
	}
	for i := range p.buttons.Labels {
		if id == promptButtonID(i) && p.armed {
			return m.promptPress(i)
		}
	}
	return m, nil
}

// promptView draws the prompt at most maxW wide, with its clickable parts.
func (m Model) promptView(maxW int) overlay {
	t, p := m.theme, m.prompt
	w := min(formMaxW, maxW)
	in := w - 6
	var lines []string
	var hits []hitArea
	add := func(s string) { lines = append(lines, "  "+s) }
	lines = append(lines, "")
	for i, f := range p.fields {
		label := t.muted.Render(f.Label)
		if i == p.focus {
			label = t.accent.Bold(true).Render(f.Label)
		}
		hits = append(hits, hitArea{layerModal + promptFieldID(i), 3, len(lines), in, 2})
		if i == p.focus {
			label = t.accent.Render(t.G.sel) + " " + label
			lines = append(lines, label)
		} else {
			add(label)
		}
		add(f.View())
		lines = append(lines, "")
	}
	if p.note != "" {
		add(t.muted.Render(truncate(p.note, in, t.G.ellipsis)))
		lines = append(lines, "")
	}
	row, spans := p.buttons.View(func(i int, focused bool) lipgloss.Style {
		st := lipgloss.NewStyle()
		if focused {
			st = t.accent.Bold(true).Reverse(true)
		}
		if m.hover == layerModal+promptButtonID(i) {
			st = st.Bold(true)
		}
		return st
	})
	for i, s := range spans {
		hits = append(hits, hitArea{layerModal + promptButtonID(i), 3 + s[0], len(lines), s[1], 1})
	}
	add(row)
	lines = append(lines, "")
	if p.err != "" {
		for _, l := range strings.Split(lipgloss.Wrap(p.err, max(in, 1), " "), "\n") {
			add(t.bad.Render(l))
		}
		lines = append(lines, "")
	}
	return overlay{pane(t, p.title, strings.Join(lines, "\n"), w, len(lines)+2, true), clipHits(hits, w)}
}
