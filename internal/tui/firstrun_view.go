package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

const (
	firstRunMaxW   = 76
	firstRunLabelW = 8 // "Glyphs", "Mouse" and "Runtime", padded
)

var (
	boxNotes   = [6]string{noteCheckUpdates, noteAutoUpdate, noteStartAtLogin, noteConnectBrowsers, noteDeskApp, noteDeskLinks}
	mouseNotes = []string{noteMouseAll, noteMouseCell, noteMouseOff}
)

// glyphNote shows a glyph set's icons for downloading, paused and done;
// for auto, those of the set it picks here, and why.
func (m Model) glyphNote(i int) string {
	set := glyphSet(glyphChoices[i], m.o.NerdFont)
	g := NewTheme(set).G
	s := g.icon(store.Active) + " " + g.icon(store.Paused) + " " + g.icon(store.Done)
	switch {
	case glyphChoices[i] == "auto" && set == "nerd":
		s += "  " + noteNerdFound
	case glyphChoices[i] == "auto":
		s += "  " + noteNoNerdFont
	case set == "nerd":
		s += "  " + noteNerdFont
	}
	return s
}

// videoNote says whether yt-dlp was found, and how to get it when not.
func (m Model) videoNote() string {
	if v := m.first.video; v.Found() {
		if v.Version == "" {
			return textVideoFound
		}
		return fmt.Sprintf(fmtVideoFound, v.Version)
	}
	return textVideoMissing
}

// runtimeNote says which runtime auto finds, or that none is usable.
func (m Model) runtimeNote() string {
	if r := m.first.video.Runtime; r.OK {
		return fmt.Sprintf(fmtRuntimeFound, r.Name, r.Version)
	}
	return textRuntimeNone
}

// firstRunView draws the screen at most maxW by maxH, with its clickable
// parts. When the height is tight it drops the "coming later" text, then
// the blank lines, so the Start line, the error and the keys always show.
func (m Model) firstRunView(maxW, maxH int) overlay {
	w := min(firstRunMaxW, maxW)
	var lines []string
	var hits []hitArea
	for level := 0; level <= 2; level++ {
		if lines, hits = m.firstRunLines(w, level); len(lines)+2 <= maxH {
			break
		}
	}
	t := m.theme
	return overlay{pane(t, titleWelcome, strings.Join(lines, "\n"), w, min(len(lines)+2, maxH), true), clipHits(hits, w)}
}

// firstRunLines lays the screen out w wide. level 1 leaves out the
// "coming later" text, level 2 also the blank lines.
func (m Model) firstRunLines(w, level int) ([]string, []hitArea) {
	t, f := m.theme, m.first
	in := max(w-6, 1)
	var lines []string
	var hits []hitArea
	spacer := func() {
		if level < 2 {
			lines = append(lines, "")
		}
	}
	add := func(s string) { lines = append(lines, "  "+s) }
	hit := func(stop int, opt string, x, w int) {
		hits = append(hits, hitArea{layerModal + frIDs[stop] + opt, 3 + x, len(lines), w, 1})
	}
	focused := func(stop int, s string) string {
		if f.focus == stop {
			return t.accent.Bold(true).Render(s)
		}
		return s
	}
	for _, l := range strings.Split(ansi.Wordwrap(textWelcome, in, ""), "\n") {
		add(l)
	}
	spacer()
	label := t.muted.Render(labelSaveTo)
	if f.focus == frDir {
		label = t.accent.Bold(true).Render(labelSaveTo)
	}
	add(label)
	hit(frDir, "", 0, in)
	add(f.dir.View())
	hit(frDir, "", 0, in)
	spacer()
	for i, b := range f.boxes {
		stop := frCheck + i
		if !f.offered(stop) {
			continue
		}
		box := focused(stop, b.View())
		bw := lipgloss.Width(box)
		add(box + "  " + t.muted.Render(truncate(boxNotes[i], max(in-bw-2, 0), t.G.ellipsis)))
		hit(stop, "", 0, bw)
	}
	choice := func(stop int, label string, opts []string, note string) {
		row := focused(stop, fmt.Sprintf("%-*s", firstRunLabelW, label))
		x := lipgloss.Width(row)
		for i, o := range opts {
			s := " " + o + " "
			if i == f.choice[stop-frMouse] {
				s = "[" + o + "]"
				if f.focus == stop {
					s = t.accent.Bold(true).Render(s)
				}
			}
			row += " " + s
			hits = append(hits, hitArea{layerModal + frIDs[stop] + "=" + strconv.Itoa(i), 3 + x + 1, len(lines) + 1, lipgloss.Width(s), 1})
			x += 1 + lipgloss.Width(s)
		}
		add(row + "   " + t.muted.Render(truncate(note, max(in-x-3, 0), t.G.ellipsis)))
	}
	choice(frMouse, labelMouse, mouseChoices, mouseNotes[f.choice[0]])
	choice(frGlyphs, labelGlyphs, glyphChoices, m.glyphNote(f.choice[1]))
	add(fmt.Sprintf("%-*s", firstRunLabelW, labelVideo) + " " + t.muted.Render(truncate(m.videoNote(), max(in-firstRunLabelW-1, 0), t.G.ellipsis)))
	if f.offered(frRuntime) {
		choice(frRuntime, labelRuntime, runtimeChoices, m.runtimeNote())
	}
	if level == 0 {
		spacer()
		for _, l := range strings.Split(ansi.Wordwrap(textLater, in, ""), "\n") {
			add(t.muted.Render(l))
		}
		spacer()
	}
	btn := form.Buttons{Labels: []string{btnStart}, Focus: -1}
	if f.focus == frStart {
		btn.Focus = 0
	}
	row, spans := btn.View(func(_ int, focused bool) lipgloss.Style {
		if focused {
			return t.accent.Bold(true).Reverse(true)
		}
		return lipgloss.NewStyle()
	})
	label = fmt.Sprintf(fmtFirstRunLater, m.o.Prog)
	if f.busy {
		label = textSaving
	}
	add(row + "  " + t.muted.Render(truncate(label, max(in-lipgloss.Width(row)-2, 0), t.G.ellipsis)))
	hit(frStart, "", spans[0][0], spans[0][1])
	if f.err != "" {
		add(t.bad.Render(truncate(f.err, in, t.G.ellipsis)))
	} else {
		spacer()
	}
	add(t.muted.Render(truncate(textFirstRunKeys, in, t.G.ellipsis)))
	return lines, hits
}
