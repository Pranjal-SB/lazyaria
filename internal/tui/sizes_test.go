package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// Every screen and overlay draws at any size, down to 1x1, without a panic.
func TestTinySizesDraw(t *testing.T) {
	t.Parallel()
	opens := map[string][]tea.Msg{
		"list":   nil,
		"help":   {key("?")},
		"remove": {key("x")},
		"add":    {key("a")},
		"dup":    {key("a"), tea.PasteMsg{Content: "https://e.example/a.iso"}, addMsg{dup: &store.Job{ID: "x", Num: 3}}},
		"limit":  {key("l")},
		"menu":   {tea.MouseClickMsg{X: 10, Y: 8, Button: tea.MouseRight}},
	}
	for name, msgs := range opens {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Model is a value: every size starts from the same opened screen.
			base := update(sampleModel(t, 120, 32), msgs...)
			base.o.Now = func() time.Time { return goldenNow }
			before := base.View().Content
			for w := 1; w <= 20; w++ {
				for h := 1; h <= 5; h++ {
					t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
						m := update(base, tea.WindowSizeMsg{Width: w, Height: h})
						m.View()
						update(m, tea.MouseMotionMsg{X: w / 2, Y: h / 2}, tea.MouseClickMsg{X: w / 2, Y: h / 2, Button: tea.MouseLeft})
					})
				}
			}
			if base.View().Content != before {
				t.Fatal("a size's run changed the shared screen it started from")
			}
		})
	}
}

// On a terminal too short for the footer, its keys cannot be clicked, and
// a double click that opens the remove dialog never presses one of its
// buttons, at any width.
func TestDoubleClickNeverDeletes(t *testing.T) {
	t.Parallel()
	es := schemaEntries(t)
	for _, h := range []int{5, 24} {
		for w := 66; w <= 86; w++ {
			t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
				t.Parallel()
				m := sampleModel(t, w, h)
				footer, tested := m.layout().footY < h, 0
				press := func(x, y int) Model {
					return update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
				}
				for _, l := range m.layers() {
					if !strings.HasPrefix(l.GetID(), layerBtn) { // only a footer key can open the dialog
						continue
					}
					if !footer {
						t.Fatalf("footer key %s is clickable with no footer drawn", l.GetID())
					}
					// A key runs the same action from any of its cells, so
					// one click tells whether it opens the dialog at all.
					if !press(l.GetX(), l.GetY()).remove.open() {
						tested++
						continue
					}
					for y := l.GetY(); y < l.GetY()+l.Height(); y++ {
						for x := l.GetX(); x < l.GetX()+l.Width(); x++ {
							tested++
							c := press(x, y)
							if !c.remove.open() {
								t.Fatalf("%s opened the dialog from one cell but not from %d,%d", l.GetID(), x, y)
							}
							kind, id := hit(c.compose(), x, y)
							if kind != "modal" || id == "" {
								continue
							}
							if r := update(c, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); !r.remove.open() {
								t.Fatalf("a double click at %d,%d pressed the dialog's %s button", x, y, id)
							}
						}
					}
				}
				if footer && tested == 0 {
					t.Fatal("the footer is drawn but none of its keys was clicked")
				}
				// Over the settings and first-run screens a double click on a
				// footer key or a row under them opens no dialog. What's new,
				// like the key help, closes on the first click, so only the
				// click that closes it is checked.
				set, _ := m.run(actSettings)
				set = update(set, configListMsg{seq: set.listSeq, es: es, show: true})
				if !set.set.open || len(set.set.entries) == 0 {
					t.Fatal("the settings screen did not open with its list")
				}
				news, _ := m.openWhatsNew()
				for name, s := range map[string]Model{"settings": set, "first run": m.openFirstRun(firstRunListMsg{}), "what's new": news} {
					for _, l := range m.layers() {
						if !strings.HasPrefix(l.GetID(), layerBtn) && !strings.HasPrefix(l.GetID(), layerRow) {
							continue
						}
						// The screen's backdrop takes the clicks; routing must hold without it too.
						kind, id, _ := strings.Cut(l.GetID(), ":")
						if c, _ := s.click(kind, id); c.remove.open() {
							t.Fatalf("a click on %s under the %s screen opened the remove dialog", l.GetID(), name)
						}
						if name == "what's new" {
							continue
						}
						x, y := l.GetX(), l.GetY()
						c := update(s, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft},
							tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
						if c.remove.open() {
							t.Fatalf("a double click at %d,%d over the %s screen opened the remove dialog", x, y, name)
						}
					}
				}
			})
		}
	}
}

// Every footer key is clickable exactly where it is drawn, also when the
// keys are wider than the terminal.
func TestFooterKeysUnderClick(t *testing.T) {
	for _, w := range append([]int{70, 80, 120}, rangeInts(20, 60)...) {
		m := sampleModel(t, w, 24)
		l := m.layout()
		c := m.compose()
		screen := strings.Split(c.Render(), "\n")
		labels := map[string]string{}
		for _, h := range m.hints() {
			labels[layerBtn+h.action] = h.key + " " + h.label
		}
		_, areas := m.footer(l)
		for y := l.footY; y < l.h; y++ {
			line := ansi.Strip(screen[y])
			for x := range w {
				kind, id := hit(c, x, y)
				if kind != "btn" {
					continue
				}
				i := slices.IndexFunc(areas, func(a area) bool { return a.id == layerBtn+id })
				a := areas[i]
				if drawn := ansi.Cut(line, a.x, a.x+a.w); drawn != labels[a.id] || a.x+a.w > w || l.footY+a.y != y {
					t.Fatalf("%d wide: a click at %d,%d runs %s, but %q is drawn there", w, x, y, id, drawn)
				}
			}
		}
	}
}

// Keys that do not fit on one row go on a second when the terminal is
// wider than 80 columns, and the list gives up that row. On 80 columns
// or fewer the footer is one row: the least important keys go, and help
// and quit stay.
func TestFooterWraps(t *testing.T) {
	for _, tc := range []struct {
		w, h, rows int
		dropped    string
	}{
		{120, 32, 1, ""},
		{100, 24, 1, ""},
		{80, 24, 1, ""},
		{70, 20, 1, ""},
		{40, 24, 1, actSettings},
	} {
		m := sampleModel(t, tc.w, tc.h)
		l := m.layout()
		if len(l.hints) != tc.rows || l.footY != tc.h-tc.rows || l.list.y+l.list.h != l.footY {
			t.Errorf("%dx%d: %d footer rows at %d, list ends at %d; want %d rows", tc.w, tc.h, len(l.hints), l.footY, l.list.y+l.list.h, tc.rows)
		}
		hs := m.hints()
		if !hasHint(hs, actHelp) || !hasHint(hs, actQuit) {
			t.Errorf("%dx%d: help or quit dropped from %v", tc.w, tc.h, hs)
		}
		if tc.dropped != "" && hasHint(hs, tc.dropped) {
			t.Errorf("%dx%d: %s kept in %v", tc.w, tc.h, tc.dropped, hs)
		}
		if tc.dropped == "" && len(hs) != len(m.allHints(l.narrow())) {
			t.Errorf("%dx%d: keys dropped: %v", tc.w, tc.h, hs)
		}
		if got := strings.Count(m.View().Content, "\n") + 1; got != tc.h {
			t.Errorf("%dx%d: the screen is %d lines", tc.w, tc.h, got)
		}
	}
}

// A click on a key in the footer's second row runs it.
func TestClickSecondFooterRow(t *testing.T) {
	m := update(sampleModel(t, 84, 24), key("4"))
	_, areas := m.footer(m.layout())
	i := slices.IndexFunc(areas, func(a area) bool { return a.id == layerBtn+actSettings })
	if i < 0 || areas[i].y != 1 {
		t.Fatalf("settings key at %+v, want it on the second row", areas)
	}
	if m = click(m, areas[i].x, m.layout().footY+1); !m.set.open {
		t.Fatal("a click on the settings key did not open the settings screen")
	}
}

func rangeInts(lo, hi int) []int {
	var out []int
	for i := lo; i <= hi; i++ {
		out = append(out, i)
	}
	return out
}
