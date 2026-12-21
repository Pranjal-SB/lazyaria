package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

type seedCall struct {
	ids     []string
	ratio   *float64
	minutes *int
}

type firstLastCall struct {
	ids []string
	on  bool
}

// fake is an in-process daemon behind a real socket.
type fake struct {
	bus *daemon.Bus

	mu         sync.Mutex
	jobs       []*store.Job
	noNums     bool // a daemon older than job numbers: ignores Nums, every Num is 0
	adds       []daemon.AddParams
	addErr     error
	addState   store.State // when set, Add answers a job in this state
	paused     []string
	removed    []string
	deleted    bool
	refreshed  []string // id, link of each RefreshURI
	refreshErr error    // returned by RefreshURI
	seeds      []seedCall
	seedErr    error // returned by SetSeedLimits
	firstLast  []firstLastCall
	undone     []string // tokens passed to Undo
	kept       []string // folders Remove reports kept
	moves      []moveCall
	moveResult daemon.MoveResult // Move answers this
	overrides  map[string]string
	restarts   int

	pid          int    // reported by Status
	restartErr   error  // returned by RestartEngine
	engineState  string // reported by Hello; default ready
	dropAdded    bool   // Add answers but keeps no row, as if removed at once
	version      string
	upgrades     int
	stops        int
	snapLimit    int            // limit of the last Snapshot
	snapIDs      []string       // ids of the last Snapshot
	snapPrefixes []string       // id prefixes of the last Snapshot
	details      daemon.Details // Details answers this, with the asked job
	detailsID    string         // id of the last Details
	hangups      int            // Snapshot and Add calls that hang up, as a daemon re-executing itself does
	helloHangs   int            // Hello calls that hang up, as a daemon exiting on idle does
	newPID       int            // when set, the daemon after a hang-up is another process; -1: none comes back
	stop         func()
	restart      func(pid int)
}

func (f *fake) All() (map[string]string, error) { return f.overrides, nil }

func (f *fake) Hello(ctx context.Context, _ ipc.HelloParams) (ipc.HelloResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hangup(ctx, &f.helloHangs) {
		return ipc.HelloResult{}, nil
	}
	v := f.version
	if v == "" {
		v = "dev"
	}
	state := cmp.Or(f.engineState, "ready")
	return ipc.HelloResult{DaemonVersion: v, Protocol: 1, EngineState: state}, nil
}

func (f *fake) Status(context.Context) (ipc.Status, error) {
	return ipc.Status{PID: f.pid, Mode: "on-demand", Uptime: 75, EngineState: "ready", Aria2Version: "1.37.0", DownloadDir: "/dl"}, nil
}

// Upgrade "re-executes" the same old binary: nothing changes.
func (f *fake) Upgrade(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upgrades++
	return nil
}

// Stop runs the test's stop hook, which may end a stand-in process.
func (f *fake) Stop(context.Context) error {
	f.mu.Lock()
	f.stops++
	fn := f.stop
	f.mu.Unlock()
	if fn != nil {
		fn()
	}
	return nil
}

func (f *fake) RestartEngine(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restarts++
	return f.restartErr
}

func (f *fake) Add(ctx context.Context, p daemon.AddParams) (*store.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.adds = append(f.adds, p)
	if f.hangup(ctx, &f.hangups) {
		return nil, nil
	}
	if f.addErr != nil {
		if sk, ok := errors.AsType[*daemon.SkippedError](f.addErr); ok {
			return sk.Existing, f.addErr
		}
		return nil, f.addErr
	}
	j := &store.Job{ID: store.NewID(), Num: int64(len(f.adds)), Kind: "http", State: store.Queued, URIs: p.URIs, Name: "file", Dir: p.Dir}
	if f.addState != "" {
		j.State = f.addState
	}
	if !f.dropAdded {
		f.jobs = append(f.jobs, j)
	}
	return j, nil
}

func (f *fake) Pause(_ context.Context, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused = append(f.paused, ids...)
	return nil
}

func (f *fake) Resume(context.Context, []string) error { return nil }
func (f *fake) PauseAll(context.Context) error         { return nil }
func (f *fake) ResumeAll(context.Context) error        { return nil }

func (f *fake) Remove(_ context.Context, ids []string, del bool) (string, []string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed, f.deleted = append(f.removed, ids...), del
	return "tok", f.kept, nil
}

func (f *fake) Undo(_ context.Context, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.undone = append(f.undone, token)
	return nil
}

func (f *fake) RefreshURI(_ context.Context, id, uri string) (*store.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshed = append(f.refreshed, id, uri)
	return nil, f.refreshErr
}

// moveCall is one Move: the job ids in the order given, and the direction.
type moveCall struct {
	ids []string
	to  string
}

func (f *fake) Move(_ context.Context, ids []string, to string) (daemon.MoveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.moves = append(f.moves, moveCall{ids, to})
	return f.moveResult, nil
}
func (f *fake) SetLimit(context.Context, string, int64, int64) error { return nil }
func (f *fake) SetSeedLimits(_ context.Context, ids []string, ratio *float64, minutes *int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seeds = append(f.seeds, seedCall{ids, ratio, minutes})
	return f.seedErr
}
func (f *fake) SetFirstLast(_ context.Context, ids []string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.firstLast = append(f.firstLast, firstLastCall{ids, on})
	return nil
}
func (f *fake) StopSeeding(context.Context, []string) error { return nil }

func (f *fake) Snapshot(ctx context.Context, flt store.Filter) daemon.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapLimit, f.snapIDs, f.snapPrefixes = flt.Limit, flt.IDs, flt.IDPrefixes
	if f.hangup(ctx, &f.hangups) {
		return daemon.Snapshot{}
	}
	var js []*store.Job
	for _, j := range f.jobs {
		if len(flt.IDPrefixes) > 0 && !slices.ContainsFunc(flt.IDPrefixes, func(p string) bool { return strings.HasPrefix(j.ID, p) }) {
			continue
		}
		if len(flt.Nums) > 0 && !f.noNums && !slices.Contains(flt.Nums, j.Num) {
			continue
		}
		c := *j
		if f.noNums {
			c.Num = 0
		}
		js = append(js, &c)
	}
	return daemon.Snapshot{Jobs: js}
}

func (f *fake) Details(_ context.Context, id string, cells int) (daemon.Details, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detailsID = id
	d := f.details
	for _, j := range f.jobs {
		if j.ID == id {
			c := *j
			d.Job = &c
			return d, nil
		}
	}
	return daemon.Details{}, store.ErrNotFound
}

// hangup cuts the current call off, as a daemon re-executing itself does,
// while the count n points at is above 0. f.mu must be held.
func (f *fake) hangup(ctx context.Context, n *int) bool {
	if *n == 0 {
		return false
	}
	*n--
	go f.restart(f.newPID)
	f.mu.Unlock()
	<-ctx.Done()
	f.mu.Lock()
	return true
}

func (f *fake) Search(context.Context, string, int, int) ([]*store.Job, error) { return nil, nil }
func (f *fake) Subscribe(progress bool) *daemon.Sub                            { return f.bus.Subscribe(progress) }
func (f *fake) SetObservers(int)                                               {}
func (f *fake) SetClients(int)                                                 {}

func (f *fake) ConfigList(context.Context) ([]config.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ents, _, err := config.Load("", nil, f, nil)
	return ents, err
}

func (f *fake) ConfigSet(_ context.Context, key, value string) error {
	if err := config.Set(&config.Settings{Keys: map[string][]string{}, Theme: map[string]string{}}, key, value); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.overrides[key] = value
	return nil
}

func (f *fake) ConfigReset(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.overrides, key)
	return nil
}

// isolate points every XDG dir at a fresh short temp dir (sockets have a
// 104-byte path limit) and turns daemon auto-start off.
func isolate(t *testing.T) config.Paths {
	t.Helper()
	root, err := os.MkdirTemp("", "lac")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "c"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "s"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "d"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "r"))
	t.Setenv("LAZYARIA_DAEMON_AUTO_START", "false")
	_, p, err := resolveLocal(os.Environ(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// startFake serves a fake daemon where the CLI will look for one.
func startFake(t *testing.T) *fake {
	t.Helper()
	p := isolate(t)
	f := &fake{bus: daemon.NewBus(0), overrides: map[string]string{}}
	serve := func(pid int) func() {
		l, lock, err := ipc.Listen(p)
		if err != nil {
			t.Error(err)
			return func() {}
		}
		if pid != 0 {
			os.WriteFile(p.Lock, []byte(strconv.Itoa(pid)+"\n"), 0o600)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { ipc.Serve(ctx, l, f); close(done) }()
		return func() { cancel(); <-done; lock.Close() }
	}
	var mu sync.Mutex
	stop := serve(0)
	// restart hangs up on every client and serves again, as the same pid
	// would after an exec, or as pid when it is set; with pid -1 it stays down.
	f.restart = func(pid int) {
		mu.Lock()
		defer mu.Unlock()
		stop()
		stop = func() {}
		if pid >= 0 {
			stop = serve(pid)
		}
	}
	var once sync.Once
	f.stop = func() {
		once.Do(func() {
			mu.Lock()
			defer mu.Unlock()
			stop()
		})
	}
	t.Cleanup(f.stop)
	return f
}

// run calls a command with in as its stdin.
func run(t *testing.T, cmd func(context.Context, []string, io.Writer, io.Writer) int, in string, args ...string) (int, string, string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(in)
	t.Cleanup(func() { stdin = old })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var out, errOut bytes.Buffer
	code := cmd(ctx, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func (f *fake) Capture(context.Context, daemon.CaptureParams) (daemon.CaptureResult, error) {
	return daemon.CaptureResult{}, nil
}

func (f *fake) CapturePage(context.Context, daemon.CapturePageParams) (daemon.CaptureResult, error) {
	return daemon.CaptureResult{}, nil
}

func (f *fake) CaptureStart(context.Context, string) (daemon.CaptureItem, error) {
	return daemon.CaptureItem{}, nil
}
func (f *fake) CaptureUndo(context.Context, string) error { return nil }
func (f *fake) CaptureStatus(context.Context, []string) ([]daemon.CaptureItem, error) {
	return nil, nil
}
