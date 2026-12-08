package tui

import (
	"context"
	"io"
	"os"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// Daemon is what the TUI asks of the daemon; *ipc.Client provides it.
type Daemon interface {
	List(ctx context.Context, includeHistory bool, limit int, ids ...string) (ipc.SnapshotResult, error)
	Subscribe(ctx context.Context, progress bool) (<-chan daemon.Event, <-chan daemon.Frame, error)
	Status(ctx context.Context) (ipc.Status, error)
	Add(ctx context.Context, p daemon.AddParams) (*store.Job, error)
	Pause(ctx context.Context, ids ...string) error
	Resume(ctx context.Context, ids ...string) error
	Remove(ctx context.Context, ids []string, deleteFiles bool) (string, []string, error)
	Undo(ctx context.Context, token string) error
	Details(ctx context.Context, id string, cells int) (daemon.Details, error)
	Refresh(ctx context.Context, id, uri string) (*store.Job, error)
	SetLimit(ctx context.Context, id string, down, up int64) error
	SetSeedLimits(ctx context.Context, ids []string, ratio *float64, minutes *int) error
	SetFirstLast(ctx context.Context, ids []string, on bool) error
	PauseAll(ctx context.Context) error
	ResumeAll(ctx context.Context) error
	RestartEngine(ctx context.Context) error
	StopSeeding(ctx context.Context, ids ...string) error
	Move(ctx context.Context, ids []string, to string) (daemon.MoveResult, error)
	Search(ctx context.Context, query string, limit, offset int) ([]*store.Job, error)
	ConfigList(ctx context.Context) ([]ipc.ConfigEntry, error)
	ConfigSet(ctx context.Context, key, value string) error
	ConfigReset(ctx context.Context, key string) error
	Close() error
}

var _ Daemon = (*ipc.Client)(nil)

type Options struct {
	// Dial connects and says hello. The TUI reconnects by itself, so the
	// client must not redial (ipc.Client.Redial unset).
	Dial     func(ctx context.Context) (Daemon, error)
	Settings *config.Settings // effective values, daemon overrides applied
	// Reload re-reads the settings when the daemon says they changed; nil
	// turns live reload off.
	Reload func(ctx context.Context, d Daemon) (*config.Settings, error)
	// Setup opens the first-run screen even when ui.first_run is off.
	Setup bool
	// StartAtLogin sets the daemon up to start with the user's session;
	// nil leaves the choice off the first-run screen.
	StartAtLogin func(ctx context.Context) error
	// Browsers connects browsers to lazyaria; nil hides the Browsers tab
	// of the settings and the browser step of the first-run screen.
	Browsers BrowserSetup
	// Desktop adds lazyaria to the desktop; nil hides the Desktop tab
	// and the desktop choices of the first-run screen.
	Desktop DesktopSetup
	// LocalFiles says the interface runs on the machine whose files it may
	// read (the links file of the add form); false hides that choice, as in
	// the browser demo.
	LocalFiles bool
	CrashDir   string              // crash-<time>.log goes here
	Prog       string              // the name the binary was invoked as, for hints
	Now        func() time.Time    // nil: time.Now; tests fix it for relative times
	Program    []tea.ProgramOption // tests: input, size, colour profile
	Output     io.Writer           // where the screen is drawn; nil: standard output
	// Exec runs the commands that open files and copy text; nil starts
	// them detached from the terminal. Tests capture the command.
	Exec func(*exec.Cmd) error
	// LookPath finds programs on PATH; nil: exec.LookPath.
	LookPath func(string) (string, error)
	// NerdFont says whether ui.glyphs auto picks nerd, such as
	// NerdFontInstalled; nil picks unicode. It is asked at start and on
	// each settings reload, so it should cache what it looks up.
	NerdFont func() bool

	// OnStart is called once with the program's Send, before it runs, so a
	// host can steer the screen from outside (see SelectJob); nil: not called.
	// Send blocks until the program runs, so never call it inside OnStart.
	OnStart func(send func(tea.Msg))

	Changelog string                                                    // CHANGELOG.md, for the What's new screen
	Notes     func(ctx context.Context, version string) (string, error) // a release's notes, fetched when asked for
	UpdatedTo string                                                    // set on the first run after an update: the new version
	Version   string                                                    // this binary's version; "" is buildinfo.Version

	ctx context.Context // ends when Run returns; calls with no deadline use it
}

type selectJobMsg struct{ id string }

// SelectJob is the message that switches to the tab of job id and selects it.
func SelectJob(id string) tea.Msg { return selectJobMsg{id} }

// Probe is the program's state as AskProbe reports it, for a host that
// records the screen and must know when it has settled.
type Probe struct {
	// Seq is the daemon's sequence number the program has caught up with:
	// both its list and the events it took in are at least this new.
	Seq uint64
	// Busy says a list fetch is due, a details fetch is running or due, or
	// a selection is waiting for its job to be listed.
	Busy   bool
	Screen string // what the program draws now, styled
}

type probeMsg struct{ reply chan<- Probe }

// AskProbe is the message that sends the program's Probe on reply, in turn
// with its other messages. Reply must have room: the program does not wait.
func AskProbe(reply chan<- Probe) tea.Msg { return probeMsg{reply} }

// Run shows the TUI until the user quits. It returns the line to print
// once the terminal is restored, if downloads go on in the background.
func Run(ctx context.Context, o Options) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	o.ctx = ctx
	out := o.Output
	if out == nil {
		out = os.Stdout
	}
	opts := append([]tea.ProgramOption{tea.WithContext(ctx), tea.WithOutput(out)}, o.Program...)
	// Save the terminal's title around the program, here rather than from
	// the model: before the first frame sets one, and after the program
	// clears its own on exit, so the restore is the last word.
	saveTitle := o.Settings.UI.WindowTitle && os.Getenv("TERM") != "dumb"
	if saveTitle {
		io.WriteString(out, titlePush)
	}
	prog := tea.NewProgram(New(o), opts...)
	if o.OnStart != nil {
		o.OnStart(prog.Send)
	}
	final, err := prog.Run()
	if saveTitle {
		io.WriteString(out, titlePop)
	}
	m, ok := final.(Model)
	if ok && m.d != nil {
		m.d.Close()
	}
	if err != nil || !ok {
		return "", err
	}
	return m.note(), nil
}
