package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/tui/form"
)

// The first-run screen's focus stops, in tab order.
const (
	frDir = iota
	frCheck
	frAuto
	frLogin
	frMouse
	frGlyphs
	frStart
	frStops
)

// Hit-test ids of the stops, after layerModal; a choice adds =<index>.
var frIDs = [frStops]string{"dir", "check", "auto", "login", "mouse", "glyphs", "start"}

// actSkipFirstRun names the save that esc on the first-run screen makes.
const actSkipFirstRun = "skip_first_run"

var (
	mouseChoices = []string{"all", "cell", "off"}
	glyphChoices = []string{"auto", "unicode", "ascii", "nerd"}
)

// loginTimeout bounds setting up the login service, which stops the
// running daemon and waits for the new one.
const loginTimeout = time.Minute

// firstRun shows a few choices once, each set to what works for most
// people, so enter alone starts with all of them. The daemon saves
// them, as `config set` does; nothing writes the config file.
type firstRun struct {
	open   bool
	focus  int
	busy   bool   // the choices are being saved
	err    string // why saving failed
	dir    form.Field
	boxes  [3]form.Checkbox // updates.check, updates.auto, start with login
	choice [2]int           // ui.mouse, ui.glyphs
	login  bool             // the start-with-login choice is offered
	was    firstRunValues   // the values it opened with
}

type firstRunValues struct {
	dir           string
	check, auto   bool
	mouse, glyphs string
}

// firstRunMsg is how saving went: err from the daemon, loginErr from
// setting up the service.
type firstRunMsg struct {
	err, loginErr error
	login, dir    bool // start with login was set up; the folder changed
}

// firstRunListMsg carries the daemon's settings the screen starts from.
type firstRunListMsg struct{ es []ipc.ConfigEntry }

// maybeFirstRun opens the screen after the first connect, when
// ui.first_run asks for it or setup was run. It shows the daemon's
// values, so it first asks for them.
func (m Model) maybeFirstRun() (Model, tea.Cmd) {
	if m.firstShown || !(m.o.Setup || m.o.Settings.UI.FirstRun) {
		return m, nil
	}
	m.firstShown = true
	d := m.d
	return m, m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		es, _ := d.ConfigList(ctx) // without them, the defaults show
		return firstRunListMsg{es}
	})
}

// openFirstRun shows the screen with the daemon's values.
func (m Model) openFirstRun(es []ipc.ConfigEntry) Model {
	on := func(key string) bool {
		i := slices.IndexFunc(es, func(e ipc.ConfigEntry) bool { return e.Key == key })
		v, ok := false, i >= 0
		if ok {
			v, ok = es[i].Value.(bool)
		}
		return v || !ok // both default to on
	}
	s := m.o.Settings
	w := firstRunValues{dir: m.status.DownloadDir, check: on("updates.check"), auto: on("updates.auto"), mouse: s.UI.Mouse, glyphs: s.UI.Glyphs}
	f := firstRun{open: true, was: w, login: m.o.StartAtLogin != nil && m.status.Mode != "always"}
	f.dir = form.NewField(labelSaveTo, w.dir, "", m.theme.muted)
	f.dir.SetWidth(m.firstFieldWidth())
	f.boxes = [3]form.Checkbox{{Label: labelCheckUpdates, Checked: w.check}, {Label: labelAutoUpdate, Checked: w.auto}, {Label: labelStartAtLogin}}
	f.choice = [2]int{max(slices.Index(mouseChoices, w.mouse), 0), max(slices.Index(glyphChoices, w.glyphs), 0)}
	f.setFocus(frStart)
	m.first = f
	return m
}

func (f *firstRun) setFocus(i int) {
	f.focus = i
	f.dir.Blur()
	if i == frDir {
		f.dir.Focus()
	}
}

// move goes to the next stop, past start with login when it is not offered.
func (f *firstRun) move(delta int) {
	i := (f.focus + delta + frStops) % frStops
	if i == frLogin && !f.login {
		i = (i + delta + frStops) % frStops
	}
	f.setFocus(i)
}

// change flips the focused box or steps the focused choice.
func (f *firstRun) change(delta int) {
	switch f.focus {
	case frCheck, frAuto, frLogin:
		f.boxes[f.focus-frCheck].Toggle()
	case frMouse, frGlyphs:
		n := len(mouseChoices)
		if f.focus == frGlyphs {
			n = len(glyphChoices)
		}
		c := &f.choice[f.focus-frMouse]
		*c = ((*c+delta)%n + n) % n
	}
}

func (m Model) firstRunKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	f := &m.first
	if f.busy {
		return m, nil
	}
	switch k.String() {
	case "esc":
		return m.skipFirstRun()
	case "enter":
		return m.startFirstRun()
	case "tab", "down":
		f.move(1)
		return m, nil
	case "shift+tab", "up":
		f.move(-1)
		return m, nil
	}
	if f.focus == frDir {
		var cmd tea.Cmd
		f.dir, cmd = f.dir.Update(k)
		return m, cmd
	}
	switch k.String() {
	case "space", "right":
		f.change(1)
	case "left":
		f.change(-1)
	}
	return m, nil
}

// values are the choices as they stand.
func (f firstRun) values() firstRunValues {
	return firstRunValues{dir: expandHome(strings.TrimSpace(f.dir.Value())), check: f.boxes[0].Checked, auto: f.boxes[1].Checked,
		mouse: mouseChoices[f.choice[0]], glyphs: glyphChoices[f.choice[1]]}
}

// expandHome turns a leading ~ or ~/ into the home folder, which only
// this side knows; the daemon may run as a service with another HOME.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(h, p[1:])
}

// firstRunClick focuses or changes the part under the pointer.
func (m Model) firstRunClick(id string) (Model, tea.Cmd) {
	f := &m.first
	if f.busy {
		return m, nil
	}
	name, opt, _ := strings.Cut(id, "=")
	i := slices.Index(frIDs[:], name)
	switch {
	case i == frStart:
		return m.startFirstRun()
	case i == frMouse || i == frGlyphs:
		if n, err := strconv.Atoi(opt); err == nil {
			f.setFocus(i)
			f.choice[i-frMouse] = n
		}
	case i >= 0:
		f.setFocus(i)
		if i != frDir {
			f.change(1)
		}
	}
	return m, nil
}

// skipFirstRun keeps everything as it is and only says it was shown.
func (m Model) skipFirstRun() (Model, tea.Cmd) {
	m.first = firstRun{}
	if !m.o.Settings.UI.FirstRun || m.d == nil {
		return m, nil
	}
	return m, m.act(actSkipFirstRun, nil, func(ctx context.Context, d Daemon) error {
		return d.ConfigSet(ctx, "ui.first_run", "false")
	})
}

// startFirstRun saves the choices that changed, says the screen was
// shown, and then sets up start with login. That last step restarts the
// daemon, so it goes after every setting is saved.
func (m Model) startFirstRun() (Model, tea.Cmd) {
	f := &m.first
	if m.d == nil {
		f.err = textNotConnected
		return m, nil
	}
	now := f.values()
	var sets [][2]string
	add := func(changed bool, key, value string) {
		if changed {
			sets = append(sets, [2]string{key, value})
		}
	}
	add(now.dir != f.was.dir, "downloads.dir", now.dir)
	add(now.check != f.was.check, "updates.check", strconv.FormatBool(now.check))
	add(now.auto != f.was.auto, "updates.auto", strconv.FormatBool(now.auto))
	add(now.mouse != f.was.mouse, "ui.mouse", now.mouse)
	add(now.glyphs != f.was.glyphs, "ui.glyphs", now.glyphs)
	add(m.o.Settings.UI.FirstRun, "ui.first_run", "false")
	login := f.login && f.boxes[2].Checked
	f.busy, f.err = true, ""
	d, startAtLogin, dirChanged := m.d, m.o.StartAtLogin, now.dir != f.was.dir
	return m, m.cmd(func() tea.Msg {
		msg := firstRunMsg{dir: dirChanged}
		for _, s := range sets {
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			msg.err = d.ConfigSet(ctx, s[0], s[1])
			cancel()
			if msg.err != nil {
				return msg
			}
		}
		if login {
			ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
			defer cancel()
			msg.login, msg.loginErr = true, startAtLogin(ctx)
		}
		return msg
	})
}

// firstRunDone closes the screen, or keeps it open to show what the
// daemon refused.
func (m Model) firstRunDone(msg firstRunMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.first.busy, m.first.err = false, msg.err.Error()
		return m, nil
	}
	m.first = firstRun{}
	switch {
	case msg.loginErr != nil:
		return m, m.showToast(toast{text: msg.loginErr.Error(), bad: true})
	case msg.login:
		return m, m.showToast(toast{text: textLoginOn})
	case msg.dir:
		return m, m.showToast(toast{text: textDirLater})
	}
	return m, nil
}

func (m Model) firstFieldWidth() int { return max(min(firstRunMaxW, m.layout().w-2)-7, 1) }
