package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// Clipboard backends.
const (
	clipWlCopy = "wl-copy"
	clipXclip  = "xclip"
	clipOSC52  = "osc52"
)

// clipboardBackend is how to copy for ui.clipboard mode: auto uses
// wl-copy on Wayland, xclip on X11, else the terminal's OSC 52. Over SSH
// neither display is set, so OSC 52 copies to the local terminal. A dumb
// terminal gets no escape sequences, so "" there means nothing can copy.
func clipboardBackend(mode string, getenv func(string) string, lookPath func(string) (string, error), dumb bool) string {
	found := func(tool string) bool { _, err := lookPath(tool); return err == nil }
	switch mode {
	case clipWlCopy, clipXclip:
		return mode
	case "auto":
		switch {
		case getenv("WAYLAND_DISPLAY") != "" && found(clipWlCopy):
			return clipWlCopy
		case getenv("DISPLAY") != "" && found(clipXclip):
			return clipXclip
		}
		fallthrough
	case clipOSC52:
		if !dumb {
			return clipOSC52
		}
	}
	return ""
}

// stripControls drops control characters, so text a server chose cannot
// smuggle an escape sequence or a line break into a paste.
func stripControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// copyLink copies j's link without any user name or password in it, so
// a paste never shares them.
func (m Model) copyLink(j *store.Job) tea.Cmd {
	if len(j.URIs) == 0 {
		return note(textNoLink)
	}
	return m.copyText(textutil.StripUserinfo(j.URIs[0], ""), textCopiedLink, textSentLink)
}

// copyPath copies where a finished job's file is, else its folder.
func (m Model) copyPath(j *store.Job) tea.Cmd {
	p := j.Path
	if p == "" {
		p = j.Dir
	}
	return m.copyText(p, textCopiedPath, textSentPath)
}

// copyText puts text on the clipboard. OSC 52 cannot say whether it
// worked, so its note says the text was sent.
func (m Model) copyText(text, copied, sent string) tea.Cmd {
	text = stripControls(text)
	mode := m.o.Settings.UI.Clipboard
	switch clipboardBackend(mode, os.Getenv, m.lookPath(), m.dumb) {
	case clipOSC52:
		return tea.Batch(tea.SetClipboard(text), note(sent))
	case clipWlCopy:
		return m.pipe(text, copied, exec.Command(clipWlCopy))
	case clipXclip:
		return m.pipe(text, copied, exec.Command(clipXclip, "-selection", "clipboard"))
	}
	if mode == "off" {
		return note(textCopyOff)
	}
	return note(textNoClipboard)
}

// pipe runs c with text on its input.
func (m Model) pipe(text, copied string, c *exec.Cmd) tea.Cmd {
	run := m.runner()
	c.Stdin = strings.NewReader(text)
	return m.cmd(func() tea.Msg {
		if err := run(c); err != nil {
			return doneMsg{note: fmt.Sprintf(fmtCopyFailed, err), bad: true}
		}
		return doneMsg{note: copied}
	})
}

// note shows s in a toast.
func note(s string) tea.Cmd { return func() tea.Msg { return doneMsg{note: s} } }
