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
	// settleMax bounds the wait for one frame.
	settleMax = 5 * time.Second
)

// screen is a terminal emulator. Its lock spans each write and each read,
// so a read never sees half of a frame the program draws in one write.
type screen struct {
	mu sync.Mutex
	em *vt.SafeEmulator
}

func newScreen(cols, rows int) *screen {
	s := &screen{em: vt.NewSafeEmulator(cols, rows)}
	// Without a TTY the program does not emit \r itself: a line feed must
	// also return the cursor (LNM).
	s.em.WriteString("\x1b[20h")
	// The program asks the terminal questions; the answers go nowhere.
	go io.Copy(io.Discard, s.em)
	return s
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.em.Write(p)
}

func (s *screen) write(str string) { s.Write([]byte(str)) }

// shows reports whether the screen's characters are view's, line by line.
func (s *screen) shows(view string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines := strings.Split(view, "\n")
	for y := range s.em.Height() {
		want := ""
		if y < len(lines) {
			want = strings.TrimRight(ansi.Strip(lines[y]), " ")
		}
		if s.plain(y) != want {
			return false
		}
	}
	return true
}

// plain is row y's characters, without the cells wide ones cover.
func (s *screen) plain(y int) string {
	var b strings.Builder
	for x := range s.em.Width() {
		switch c := s.em.CellAt(x, y); {
		case c == nil:
			b.WriteByte(' ')
		case c.Content != "":
			b.WriteString(c.Content)
		case c.Width != 0:
			b.WriteByte(' ')
		}
	}
	return strings.TrimRight(b.String(), " ")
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
	sends := make(chan func(tea.Msg), 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := tui.Run(ctx, tui.Options{
			Settings: set,
			Prog:     "lazyaria",
			Now:      clk.now,
			Dial:     func(context.Context) (tui.Daemon, error) { return sim, nil },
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

	// until asks the program for its state until cond holds.
	until := func(what string, cond func(tui.Probe) bool) error {
		for deadline := time.Now().Add(settleMax); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			reply := make(chan tui.Probe, 1)
			send(tui.AskProbe(reply))
			select {
			case pr := <-reply:
				if cond(pr) {
					return nil
				}
			case <-time.After(settleMax):
				return errors.New("the program did not answer")
			}
		}
		return errors.New("the program did not " + what)
	}
	out := map[string]string{}
	show := func(file string, p float64, key string) error {
		id, ok := sim.JobID(file)
		if !ok {
			return fmt.Errorf("no job for %q", file)
		}
		clk.step.Add(1)
		sim.Beat(file, p)
		sim.mu.Lock()
		seq := sim.seq
		sim.mu.Unlock()
		// The job may change tab with the beat, and a selection sent before
		// the program lists it there lands in the old tab: select it once
		// the program has taken in the beat. Then take the frame once
		// nothing the program waits on can change it and the terminal shows
		// what the program draws.
		if err := until("take in the beat", func(pr tui.Probe) bool { return pr.Seq >= seq }); err != nil {
			return fmt.Errorf("%s@%g: %w", file, p, err)
		}
		send(tui.SelectJob(id))
		if err := until("settle", func(pr tui.Probe) bool { return !pr.Busy && scr.shows(pr.Screen) }); err != nil {
			return fmt.Errorf("%s@%g: %w", file, p, err)
		}
		want, err := sim.expectedLine(id)
		if err != nil {
			return err
		}
		if !scr.detailsOf(file, want) {
			line, _ := scr.detail(file)
			return fmt.Errorf("%s@%g: the pane shows %q, want the job in the state %+v", file, p, line, want)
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
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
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
