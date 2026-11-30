package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image/color"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
)

// The page's two sections that are not features: the file name each shows
// in the pane's strip, and the key of its frame.
const (
	RoadmapSection = "roadmap"
	InstallSection = "install.sh"
)

// The size of every recorded frame.
const (
	FrameCols = 124
	FrameRows = 32
)

var (
	// frameNow is the time a recording starts at.
	frameNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	// redrawn is how long the screen must stay unchanged to count as drawn
	// after the program took in a change; its renderer runs at 60 frames a
	// second, so this leaves room for a busy machine.
	redrawn = 120 * time.Millisecond
	// settleMax bounds the wait for one frame.
	settleMax = 5 * time.Second
)

// screen is a terminal emulator that records when it last changed.
type screen struct {
	mu   sync.Mutex
	em   *vt.SafeEmulator
	last time.Time
}

func newScreen(cols, rows int) *screen {
	s := &screen{em: vt.NewSafeEmulator(cols, rows), last: time.Now()}
	// Without a TTY the program does not emit \r itself: a line feed must
	// also return the cursor (LNM).
	s.em.WriteString("\x1b[20h")
	// The program asks the terminal questions; the answers go nowhere.
	go io.Copy(io.Discard, s.em)
	return s
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	return s.em.Write(p)
}

func (s *screen) write(str string) { s.Write([]byte(str)) }

// settle waits until the screen has not changed for quiet. The wait counts
// from the call: the program takes the daemon's events and redraws a moment
// after the step that caused them, and a draw restarts the wait.
func (s *screen) settle(quiet time.Duration) error {
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	deadline := time.Now().Add(settleMax)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		idle := time.Since(s.last)
		s.mu.Unlock()
		if idle >= quiet {
			return nil
		}
		time.Sleep(quiet - idle)
	}
	return errors.New("the screen did not settle")
}

// watched is the simulated daemon, noting which calls the program has made
// since a step began: that is how a recording knows the program has taken a
// change in, rather than guessing from the clock.
type watched struct {
	*Sim
	mu      sync.Mutex
	lists   int
	details map[string]bool // jobs whose details were fetched
}

func (w *watched) reset() {
	w.mu.Lock()
	w.lists, w.details = 0, map[string]bool{}
	w.mu.Unlock()
}

// until polls cond, under the lock, until it holds.
func (w *watched) until(what string, cond func() bool) error {
	for deadline := time.Now().Add(settleMax); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		w.mu.Lock()
		ok := cond()
		w.mu.Unlock()
		if ok {
			return nil
		}
	}
	return errors.New("the program did not " + what)
}

func (w *watched) List(ctx context.Context, history bool, limit int, ids ...string) (ipc.SnapshotResult, error) {
	r, err := w.Sim.List(ctx, history, limit, ids...)
	w.mu.Lock()
	w.lists++
	w.mu.Unlock()
	return r, err
}

func (w *watched) Details(ctx context.Context, id string, cells int) (daemon.Details, error) {
	r, err := w.Sim.Details(ctx, id, cells)
	w.mu.Lock()
	w.details[id] = true
	w.mu.Unlock()
	return r, err
}

// clock is the time of a recording: it moves only between steps, by more
// than the program waits between fetches of a job's details, so the program
// never holds a fetch back for a timer.
type clock struct{ step atomic.Int64 }

func (c *clock) now() time.Time { return frameNow.Add(time.Duration(c.step.Load()) * 2 * time.Second) }

// Record runs the terminal interface against the simulated daemon and
// returns one HTML frame per released feature for before its beat starts
// ("<file>@0") and for each stretch of the beat ("<file>@s<index>"), plus
// "hero.webp@1", "roadmap@1" and "install.sh@1". The hero comes first, then the
// features in the order given, so each frame shows the files above it done
// and those below it waiting, as a page scrolled that far would.
func Record(fs []Feature, cols, rows int) (map[string]string, error) {
	clk := new(clock)
	sim := New(clk.now)
	sim.Load(fs)
	set, _, _, err := config.Load("", nil, nil, nil)
	if err != nil {
		return nil, err
	}
	set.UI.FirstRun = false

	scr := newScreen(cols, rows)
	d := &watched{Sim: sim}
	sends := make(chan func(tea.Msg), 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := tui.Run(ctx, tui.Options{
			Settings: set,
			Prog:     "lazyaria",
			Now:      clk.now,
			Dial:     func(context.Context) (tui.Daemon, error) { return d, nil },
			Output:   scr,
			Exec:     func(*exec.Cmd) error { return errors.New("no programs run here") },
			OnStart:  func(send func(tea.Msg)) { sends <- send },
			Program: []tea.ProgramOption{
				tea.WithInput(nil), tea.WithoutSignals(),
				tea.WithWindowSize(cols, rows),
				tea.WithColorProfile(colorprofile.TrueColor),
				tea.WithEnvironment([]string{"TERM=xterm-256color"}),
			},
		})
		done <- err
	}()
	var send func(tea.Msg)
	select {
	case send = <-sends:
	case err := <-done:
		return nil, fmt.Errorf("the program ended at start: %v", err)
	}
	defer func() {
		send(tea.Quit())
		select {
		case <-done:
		case <-time.After(settleMax):
		}
		// Not closed: Close races with the reader that drains the program's
		// questions inside the emulator. That reader waits for nothing and ends
		// with the process.
	}()

	out := map[string]string{}
	show := func(file string, p float64, key string) error {
		id, ok := sim.JobID(file)
		if !ok {
			return fmt.Errorf("no job for %q", file)
		}
		d.reset()
		clk.step.Add(1)
		sim.Beat(file, p)
		sim.Advance(0)
		// The job may change tab with the beat. The program takes the
		// daemon's event and fetches the list after its debounce; a selection
		// sent before it has the new list lands in the old tab. So select
		// until the details pane shows the job in the state the daemon
		// reports, from details fetched after the beat, and the screen has
		// stopped changing.
		// A roadmap feature has no beat, so the daemon sends nothing to fetch.
		if key != frameKey(RoadmapSection, 1) {
			if err := d.until("fetch the list", func() bool { return d.lists > 0 }); err != nil {
				return fmt.Errorf("%s@%g: %w", file, p, err)
			}
		}
		why := "select the job"
		for try := 0; ; try++ {
			if try == 10 {
				return fmt.Errorf("%s@%g: the program did not %s", file, p, why)
			}
			if try > 0 {
				d.mu.Lock()
				d.details[id] = false // a retry waits for a new fetch
				d.mu.Unlock()
			}
			send(tui.SelectJob(id))
			if err := d.until("fetch the details of the job", func() bool { return d.details[id] }); err != nil {
				return fmt.Errorf("%s@%g: %w", file, p, err)
			}
			want, err := sim.expectedLine(id)
			if err != nil {
				return err
			}
			scr.waitFor(file, want)
			if err := scr.settle(redrawn); err != nil {
				return fmt.Errorf("%s@%g: %w", file, p, err)
			}
			if scr.detailsOf(file, want) {
				break
			}
			why = "select the job"
			if line, ok := scr.detail(file); ok {
				why = fmt.Sprintf("show the state %+v (the pane shows %q)", want, line)
			}
		}
		out[key] = scr.html()
		return nil
	}
	if err := show(heroFile, 1, frameKey(heroFile, 1)); err != nil {
		return nil, err
	}
	last := ""
	for _, f := range fs {
		if f.Status != statusReleased {
			continue
		}
		last = f.File
		// One frame for before the beat starts, and one in the middle of each
		// of its stretches, from the same table the page reads.
		if !beatDefs[f.Beat].doneAtZero {
			if err := show(f.File, 0, f.File+"@0"); err != nil {
				return nil, err
			}
		}
		for i, sg := range segsOf(f.Beat) {
			if err := show(f.File, (sg.From+sg.To)/2, segKey(f.File, i)); err != nil {
				return nil, err
			}
		}
	}
	// The page's "Coming next" section shows the first roadmap feature, which
	// puts the program on its Waiting tab; its install section shows the
	// Finished tab, where the last released feature already is.
	for _, f := range fs {
		if f.Status == statusWaiting {
			if err := show(f.File, 1, frameKey(RoadmapSection, 1)); err != nil {
				return nil, err
			}
			break
		}
	}
	if last != "" {
		for _, f := range fs {
			if f.File == last {
				out[frameKey(InstallSection, 1)] = out[segKey(last, len(segsOf(f.Beat))-1)]
			}
		}
	}
	return out, nil
}

// segKey names the frame of stretch i of a feature's beat.
func segKey(file string, i int) string { return file + "@s" + strconv.Itoa(i) }

func frameKey(file string, p float64) string { return file + "@" + strconv.FormatFloat(p, 'g', -1, 64) }

// FrameFiles is what site/src/frames holds: one HTML file per frame and
// index.json, by file name.
func FrameFiles(fs []Feature) (map[string][]byte, error) {
	frames, err := Record(fs, FrameCols, FrameRows)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	index := map[string]string{}
	for k, h := range frames {
		files[k+".html"] = []byte(h + "\n")
		index[k] = k + ".html"
	}
	b, err := json.MarshalIndent(map[string]any{"cols": FrameCols, "rows": FrameRows, "frames": index}, "", "  ")
	if err != nil {
		return nil, err
	}
	files["index.json"] = append(b, '\n')
	return files, nil
}

// jobLine is what the details pane's state line must show for the job as
// the daemon reports it now: number, state and, while it runs, percent.
type jobLine struct {
	num   int64
	label string
	pct   int // -1: none shown
}

func (l jobLine) match(line string) bool {
	if !strings.HasPrefix(line, fmt.Sprintf("#%d · ", l.num)) || !strings.Contains(line, " "+l.label) {
		return false
	}
	if l.pct < 0 {
		return strings.HasSuffix(line, l.label)
	}
	return strings.HasSuffix(line, fmt.Sprintf(" · %d%%", l.pct))
}

// expectedLine reads the job from the simulated daemon the way the
// program's details pane shows it.
func (s *Sim) expectedLine(id string) (jobLine, error) {
	r, err := s.List(context.Background(), false, 0, id)
	if err != nil || len(r.Jobs) != 1 {
		return jobLine{}, fmt.Errorf("no job %q in the simulated daemon", id)
	}
	j := r.Jobs[0]
	l := jobLine{num: j.Num, label: j.Label, pct: -1}
	if j.State != store.Done && j.State != store.Seeding && j.TotalBytes != nil && *j.TotalBytes > 0 && j.DoneBytes != nil {
		l.pct = int(min(*j.DoneBytes*100 / *j.TotalBytes, 100))
	}
	return l, nil
}

// detail is the details pane's state line when the pane shows file under
// its "Details" frame title.
func (s *screen) detail(file string) (string, bool) {
	for y := 0; y < min(s.em.Height()-2, 8); y++ {
		if x := strings.Index(s.text(y), "Details"); x >= 0 {
			// The title sits two cells in from the frame's corner, the
			// lines below one cell in from its side.
			if !strings.HasPrefix(s.text(y + 1)[x-1:], file) {
				return "", false
			}
			return s.cells(y+2, x-1), true
		}
	}
	return "", false
}

// detailsOf reports whether the details pane shows file with the state line want.
func (s *screen) detailsOf(file string, want jobLine) bool {
	line, ok := s.detail(file)
	return ok && want.match(line)
}

// waitFor waits, bounded, until the pane shows file in state want. On a
// timeout the caller selects again and checks once more.
func (s *screen) waitFor(file string, want jobLine) {
	for deadline := time.Now().Add(settleMax / 5); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if s.detailsOf(file, want) {
			return
		}
	}
}

// cells is row y from cell x on, with its characters in full and the pane's
// border and padding cut off.
func (s *screen) cells(y, x int) string {
	var b strings.Builder
	for ; x < s.em.Width(); x++ {
		if c := s.em.CellAt(x, y); c != nil && c.Content != "" {
			b.WriteString(c.Content)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.TrimRight(strings.TrimSpace(b.String()), "│ ")
}

// text is row y as plain characters, one byte per cell: wide and drawing
// characters become spaces, which is all the callers look past.
func (s *screen) text(y int) string {
	b := make([]byte, s.em.Width())
	for x := range b {
		b[x] = ' '
		if c := s.em.CellAt(x, y); c != nil && len(c.Content) == 1 {
			b[x] = c.Content[0]
		}
	}
	return string(b)
}

// html is the screen as one <pre>: runs of cells with the same style share
// a span, and the 16 ANSI colours are classes the page styles.
func (s *screen) html() string {
	var b strings.Builder
	b.WriteString(`<pre class="tui">`)
	rows := s.em.Height()
	lines := make([]string, rows)
	for y := range rows {
		lines[y] = s.line(y)
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" { // blank rows at the end carry nothing
		lines = lines[:len(lines)-1]
	}
	b.WriteString(strings.Join(lines, "\n"))
	b.WriteString("</pre>")
	return b.String()
}

type run struct {
	open string // the span's opening tag, "" for plain text
	text strings.Builder
}

func (s *screen) line(y int) string {
	var runs []*run
	for x := 0; x < s.em.Width(); x++ {
		c := s.em.CellAt(x, y)
		if c == nil || c.Width == 0 && c.Content == "" && x > 0 {
			continue
		}
		txt := c.Content
		if txt == "" {
			txt = " "
		}
		// A full block is painted as a background so adjacent cells tile
		// whatever the font's advance; the text stays a space.
		blk := txt == "\u2588"
		if blk {
			txt = " "
		}
		open := spanOpen(c.Style, blk)
		if n := len(runs); n == 0 || runs[n-1].open != open {
			runs = append(runs, &run{open: open})
		}
		runs[len(runs)-1].text.WriteString(html.EscapeString(txt))
	}
	// Trailing blanks with no style are noise.
	for len(runs) > 0 {
		last := runs[len(runs)-1]
		if last.open != "" {
			break
		}
		t := strings.TrimRight(last.text.String(), " ")
		last.text.Reset()
		last.text.WriteString(t)
		if t != "" {
			break
		}
		runs = runs[:len(runs)-1]
	}
	var b strings.Builder
	for _, r := range runs {
		if r.open == "" {
			b.WriteString(r.text.String())
			continue
		}
		b.WriteString(r.open + r.text.String() + "</span>")
	}
	return b.String()
}

// spanOpen is the opening tag for a style, "" when the style is plain.
func spanOpen(st uv.Style, blk bool) string {
	var cls []string
	if blk {
		cls = append(cls, "blk")
	}
	var css string
	paint := func(prefix string, c color.Color) {
		if c == nil {
			return
		}
		if n, ok := basicIndex(c); ok {
			cls = append(cls, prefix+"-"+strconv.Itoa(n))
			return
		}
		r, g, bl, _ := c.RGBA()
		// Only the variable: frames.css paints it, so reverse and faint still work.
		css += fmt.Sprintf("--%s:#%02x%02x%02x;", prefix[:1], r>>8, g>>8, bl>>8)
	}
	paint("fg", st.Fg)
	paint("bg", st.Bg)
	for _, a := range []struct {
		bit  uint8
		name string
	}{{uv.AttrBold, "bold"}, {uv.AttrFaint, "faint"}, {uv.AttrItalic, "italic"}, {uv.AttrReverse, "reverse"}, {uv.AttrStrikethrough, "strike"}} {
		if st.Attrs&a.bit != 0 {
			cls = append(cls, a.name)
		}
	}
	if st.Underline != uv.UnderlineNone {
		cls = append(cls, "underline")
	}
	switch {
	case len(cls) == 0 && css == "":
		return ""
	case css == "":
		return `<span class="` + strings.Join(cls, " ") + `">`
	case len(cls) == 0:
		return `<span style="` + css + `">`
	}
	return `<span class="` + strings.Join(cls, " ") + `" style="` + css + `">`
}

// basicIndex reports the palette slot of one of the 16 ANSI colours.
func basicIndex(c color.Color) (int, bool) {
	switch v := c.(type) {
	case ansi.BasicColor:
		return int(v), true
	case ansi.IndexedColor:
		return int(v), v < 16
	}
	return 0, false
}
