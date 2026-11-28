package tui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

// updateUI is the update notice and the What's new screen. The daemon
// checks for releases; the TUI only shows what it reports.
type updateUI struct {
	seen     bool // the What's new screen was opened, so the "updated" notice is done
	open     bool
	top      int    // the first line shown
	notesFor string // the version the notes below are for
	notes    string
	notesErr error
	loading  bool
}

type notesMsg struct {
	version, text string
	err           error
}

// version is this binary's version.
func (m Model) version() string {
	if m.o.Version != "" {
		return m.o.Version
	}
	return buildinfo.Version
}

// newerVersion is a release newer than this TUI that the daemon installed
// meanwhile, else one it says is available, else "". A dev build never
// counts anything as newer.
func (m Model) newerVersion() string {
	u := m.status.Update
	switch {
	case u.Installed != "" && ipc.Older(m.version(), u.Installed):
		return u.Installed
	case u.Available && ipc.Older(m.version(), u.Latest):
		return u.Latest
	}
	return ""
}

// updateNotice is the quiet line at the bottom right, or "".
func (m Model) updateNotice() string {
	sep, k := "·", m.keyFor(actWhatsNew)
	if m.theme.G.up == asciiGlyphs.up {
		sep = "-"
	}
	var s string
	switch v := m.newerVersion(); {
	case v != "" && v == m.status.Update.Installed:
		s = fmt.Sprintf(fmtUpdatedTo, v, sep, k)
	case v != "":
		s = fmt.Sprintf(fmtAvailable, m.theme.G.up, v, sep, k)
	case m.o.UpdatedTo != "" && !m.upd.seen:
		s = fmt.Sprintf(fmtUpdatedTo, m.o.UpdatedTo, sep, k)
	}
	if k == "" { // a binding left What's new with no key to name
		s, _, _ = strings.Cut(s, " "+sep+" ")
	}
	return s
}

// noticeLeft right-aligns the notice in the footer's free room, or is
// blank when it does not fit.
func (m Model) noticeLeft(room int) string {
	n := m.updateNotice()
	if n == "" || cellWidth(n)+2 > room {
		return " "
	}
	return " " + strings.Repeat(" ", room-cellWidth(n)-1) + m.theme.muted.Render(n)
}

// updateEvent applies update.available and update.installed to the status.
func (m *Model) updateEvent(ev daemon.Event) {
	str := func(k string) string { s, _ := ev.Data[k].(string); return s }
	u := &m.status.Update
	switch ev.Type {
	case "update.available":
		u.Latest, u.Available, u.NotesURL, u.Command = str("latest"), true, str("notes_url"), str("command")
	case "update.installed":
		u.Installed, u.Available, u.NotesURL = str("installed"), false, str("notes_url")
	}
}

// openWhatsNew shows the screen and fetches the newer version's notes,
// only now that someone asked for them.
func (m Model) openWhatsNew() (Model, tea.Cmd) {
	m.upd.open, m.upd.top, m.upd.seen = true, 0, true
	v, fetch := m.newerVersion(), m.o.Notes
	if v == "" || fetch == nil || (v == m.upd.notesFor && m.upd.notesErr == nil) {
		return m, nil
	}
	m.upd.notesFor, m.upd.notes, m.upd.notesErr, m.upd.loading = v, "", nil, true
	return m, m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		text, err := fetch(ctx, v)
		return notesMsg{v, text, err}
	})
}

func (m *Model) gotNotes(msg notesMsg) {
	if msg.version == m.upd.notesFor {
		m.upd.loading, m.upd.notes, m.upd.notesErr = false, plain(msg.text), msg.err
	}
}

// plain drops control characters from text off the network, so it cannot
// move the cursor or change the terminal.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

func (m Model) whatsNewKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	l := m.layout()
	page := max(l.h-6, 1) // as whatsNewView lays it out
	maxTop := max(len(m.whatsNewLines(m.whatsNewWidth(l.w-2)))-page, 0)
	switch a := m.actionFor(k.String()); {
	case a == actWhatsNew || a == actQuit || k.String() == "esc":
		m.upd.open = false
	case a == actDown:
		m.upd.top++
	case a == actUp:
		m.upd.top--
	case a == actPageDown:
		m.upd.top += page
	case a == actPageUp:
		m.upd.top -= page
	}
	m.upd.top = min(max(m.upd.top, 0), maxTop)
	return m, nil
}

func (m Model) whatsNewWidth(maxW int) int { return min(maxW, 84) }

// whatsNewLines is the screen's text at width w: the newer version's
// release notes, then this version's changelog section.
func (m Model) whatsNewLines(w int) []string {
	t, u := m.theme, m.status.Update
	var lines []string
	add := func(s string) {
		for _, l := range strings.Split(ansi.Wordwrap(s, max(w-4, 10), ""), "\n") {
			lines = append(lines, " "+l)
		}
	}
	if v := m.newerVersion(); v != "" {
		lines = append(lines, " "+t.bold.Render(fmt.Sprintf(fmtNewerVersion, v)))
		switch {
		case m.upd.loading:
			add(textLoadingNotes)
		case m.upd.notesErr != nil || m.o.Notes == nil:
			add(plain(fmt.Sprintf(fmtNotesFailed, m.upd.notesErr, u.NotesURL)))
		case strings.TrimSpace(m.upd.notes) == "":
			add(textNoNotes)
		default:
			add(strings.TrimSpace(m.upd.notes))
		}
		if v == u.Installed {
			add(fmt.Sprintf(fmtRestartToUse, m.o.Prog))
		} else if u.Command != "" {
			add(fmt.Sprintf(fmtUpdateWith, u.Command))
		}
		lines = append(lines, "")
	}
	lines = append(lines, " "+t.bold.Render(fmt.Sprintf(fmtThisVersion, m.version())))
	sec := changelogSection(m.o.Changelog, m.version())
	if sec == "" {
		sec = textNoNotes
	}
	add(sec)
	return lines
}

func (m Model) whatsNewView(maxW, maxH int) overlay {
	w := m.whatsNewWidth(maxW)
	lines := m.whatsNewLines(w)
	bodyH := max(maxH-4, 1) // the border, a blank line and the keys
	top := min(m.upd.top, max(len(lines)-bodyH, 0))
	shown := append(lines[top:min(top+bodyH, len(lines))], "", " "+m.theme.muted.Render(textWhatsNewKeys))
	return overlay{body: pane(m.theme, titleWhatsNew, strings.Join(shown, "\n"), w, min(len(shown)+2, maxH), true)}
}

// changelogSection is the text under version's heading in a Keep a
// Changelog file, or under [Unreleased] for a build that is not a release.
func changelogSection(log, version string) string {
	want := []string{"## [" + version + "]", "## [v" + version + "]"}
	if version == "dev" {
		want = []string{"## [Unreleased]"}
	}
	var out []string
	in := false
	for _, l := range strings.Split(strings.ReplaceAll(log, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "## ") {
			if in {
				break
			}
			for _, h := range want {
				in = in || strings.HasPrefix(l, h)
			}
			continue
		}
		if in {
			out = append(out, l)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
