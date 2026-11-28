package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// XTWINOPS: save the window title on the terminal's stack, and restore it.
const (
	titlePush = "\x1b[22;0t"
	titlePop  = "\x1b[23;0t"
)

// windowTitle fills ui.title_format from the summary: {down} and {up}
// are speeds, {active}, {waiting} and {done} counts. Anything else in
// braces stays as typed. Control characters are dropped, so the title
// can never end its escape sequence and start another.
func windowTitle(format string, s daemon.Summary, si bool) string {
	r := strings.NewReplacer(
		"{down}", fmt.Sprintf(fmtSpeed, textutil.Bytes(s.Down, si)),
		"{up}", fmt.Sprintf(fmtSpeed, textutil.Bytes(s.Up, si)),
		"{active}", strconv.Itoa(s.Active),
		"{waiting}", strconv.Itoa(s.Waiting),
		"{done}", strconv.Itoa(s.Done),
	)
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, r.Replace(format))
}

// title is the window title the settings ask for; "" sets none. The
// program clears a title it set when it exits.
func (m Model) title() string {
	if !m.o.Settings.UI.WindowTitle || m.dumb {
		return ""
	}
	return windowTitle(m.o.Settings.UI.TitleFormat, m.summary, m.o.Settings.UI.Units == "si")
}
