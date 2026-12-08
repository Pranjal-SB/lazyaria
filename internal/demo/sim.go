// Package demo is a simulated daemon: jobs that move along on a clock the
// caller drives, so the terminal interface can run with no aria2c, socket
// or database (in a browser, or to record frames at build time).
package demo

import (
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/supervisor"
)

const (
	dir     = "/home/you/Downloads"
	history = 120 // speed samples kept
)

type job struct {
	j      *store.Job
	feat   *Feature // set for loaded jobs: the beat that drives them
	speed  float64  // bytes/s at full pace
	conns  int
	free   bool // a visitor acted on it: Advance moves it and beats leave it alone
	pieces []bool
}

// Sim implements tui.Daemon. Time moves only when Advance is called.
type Sim struct {
	mu      sync.Mutex
	now     func() time.Time
	jobs    []*job
	seq     uint64
	num     int64
	speed   []daemon.SpeedSample
	removed map[string][]*job
	cfg     map[string]string
	engine  string
	ev      chan daemon.Event
	fr      chan daemon.Frame
}

// New returns a sim with no jobs; now stamps its jobs and speed samples.
func New(now func() time.Time) *Sim {
	return &Sim{now: now, removed: map[string][]*job{}, cfg: map[string]string{}, engine: supervisor.PhaseReady,
		ev: make(chan daemon.Event, 256), fr: make(chan daemon.Frame, 1)}
}

// Run calls Advance every tick until ctx ends.
func (s *Sim) Run(ctx context.Context, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Advance(tick)
		}
	}
}

// seed is a stable number for a file name, so frames repeat.
func seed(name string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return h.Sum64()
}

// Origin is the public address the simulated downloads come from. It must equal
// ORIGIN in site/src/data/site.mjs; site/test/build.test.mjs checks that.
const Origin = "https://lazyaria.psbhatnagar.in"

func baseURL(name string) string { return Origin + "/" + name }

func speedFor(name string) float64 { return float64(6+seed(name)%10) * (1 << 20) }

// newPieces gives x a piece count derived from its name.
func newPieces(x *job) *job {
	x.pieces = make([]bool, 96+int(seed(x.j.Name)%97))
	x.conns = 1
	return x
}

// sync marks pieces done as many as the done bytes say, the way aria2 splits
// a file: one contiguous run per connection, each starting at its own share
// of the file and growing from there. With the connections unchanged, more
// bytes only ever add pieces.
func (x *job) sync() {
	n, k := len(x.pieces), max(x.conns, 1)
	have := int(math.Round(float64(n) * float64(*x.j.DoneBytes) / float64(*x.j.TotalBytes)))
	clear(x.pieces)
	for i := range k {
		start, end := i*n/k, (i+1)*n/k
		take := end*have/n - start*have/n // the shares add up to have, each within its range
		for p := start; p < min(start+take, end); p++ {
			x.pieces[p] = true
		}
	}
}

// Advance moves every active job forward by d at its speed, sending the
// progress frame and the events the real daemon would.
func (s *Sim) Advance(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var items []daemon.ProgressItem
	for _, x := range s.jobs {
		j := x.j
		if x.feat != nil && !x.free { // a beat owns it
			continue
		}
		if j.State != store.Active {
			j.SpeedDown, j.ETASeconds = 0, nil
			continue
		}
		pace := 0.0
		if s.engine == supervisor.PhaseReady {
			pace = x.speed
		}
		if j.LimitDown > 0 {
			pace = min(pace, float64(j.LimitDown))
		}
		done := min(*j.TotalBytes, *j.DoneBytes+int64(pace*d.Seconds()))
		j.DoneBytes, j.SpeedDown = &done, int64(pace)
		item := daemon.ProgressItem{ID: j.ID, Done: done, Total: *j.TotalBytes, Down: j.SpeedDown, Conns: int64(x.conns)}
		j.ETASeconds = nil
		if pace > 0 {
			eta := time.Duration(float64(*j.TotalBytes-done)/pace) * time.Second
			secs := int64(eta / time.Second)
			j.ETASeconds, item.ETA = &secs, &eta
		}
		x.sync()
		items = append(items, item)
		if done == *j.TotalBytes {
			at := s.now()
			j.State, j.FinishedAt, j.SpeedDown, j.ETASeconds, j.Staged = store.Done, &at, 0, nil, false
			s.emit("job.updated", j)
			s.startNext()
		}
	}
	sum := s.summary()
	s.speed = append(s.speed, daemon.SpeedSample{At: s.now(), Down: sum.Down})
	s.speed = s.speed[max(0, len(s.speed)-history):]
	select { // lossy, like the real progress stream
	case s.fr <- daemon.Frame{Items: items, Summary: sum}:
	default:
	}
}

// startNext starts the oldest queued job the user added; loaded jobs are
// started by their beat only. The caller holds mu.
func (s *Sim) startNext() {
	for _, x := range s.jobs {
		if x.j.State == store.Queued && x.feat == nil {
			at := s.now()
			x.j.State, x.j.StartedAt = store.Active, &at
			s.emit("job.updated", x.j)
			return
		}
	}
}

// event queues an event without blocking; the caller holds mu.
func (s *Sim) event(ev daemon.Event) {
	s.seq++
	ev.Seq = s.seq
	select {
	case s.ev <- ev:
	default:
	}
}

func (s *Sim) emit(typ string, j *store.Job) { s.event(daemon.Event{Type: typ, Job: s.view(j)}) }

func (s *Sim) summary() daemon.Summary {
	var m daemon.Summary
	for _, x := range s.jobs {
		switch x.j.State {
		case store.Active:
			m.Active++
			m.Continuing++
			m.Down += x.j.SpeedDown
		case store.Queued, store.RetryWait:
			m.Waiting++
			m.Continuing++
		case store.Paused:
			m.Waiting++
		case store.Error:
			m.Attention++
		case store.Done:
			m.Done++
		}
	}
	return m
}

// view is j as the daemon sends it: a copy with label and actions filled.
// A roadmap feature's label carries its milestone.
func (s *Sim) view(j *store.Job) *store.Job {
	c := *j
	c.Label, c.Actions, c.Path = daemon.Label(&c), daemon.Actions(&c), daemon.PayloadPath(&c)
	if x := s.find(j.ID); x != nil && x.roadmap() && j.State == store.Queued {
		c.Label += " · " + x.feat.Milestone
	}
	return &c
}

// roadmap says the job is a feature that is not released: it never downloads.
func (x *job) roadmap() bool { return x.feat != nil && x.feat.Status == statusWaiting }

func rank(st store.State) int {
	switch st {
	case store.Error:
		return 0
	case store.Active:
		return 1
	case store.Queued, store.Paused, store.RetryWait:
		return 2
	}
	return 3
}

func (s *Sim) find(id string) *job {
	for _, x := range s.jobs {
		if x.j.ID == id {
			return x
		}
	}
	return nil
}

func (s *Sim) List(_ context.Context, _ bool, limit int, ids ...string) (ipc.SnapshotResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*store.Job
	for _, x := range s.jobs {
		if len(ids) == 0 || slices.Contains(ids, x.j.ID) {
			out = append(out, s.view(x.j))
		}
	}
	slices.SortStableFunc(out, func(a, b *store.Job) int { return cmp.Compare(rank(a.State), rank(b.State)) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return ipc.SnapshotResult{Seq: s.seq, Jobs: out, Speed: slices.Clone(s.speed), Summary: s.summary()}, nil
}

func (s *Sim) Subscribe(context.Context, bool) (<-chan daemon.Event, <-chan daemon.Frame, error) {
	return s.ev, s.fr, nil
}

func (s *Sim) Status(context.Context) (ipc.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ipc.Status{PID: 1, Mode: "demo", EngineState: s.engine, Aria2Version: "1.37.0", DownloadDir: dir}, nil
}

func (s *Sim) Add(_ context.Context, p daemon.AddParams) (*store.Job, error) {
	if len(p.URIs) == 0 {
		return nil, fmt.Errorf("the demo adds links only")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := cmp.Or(p.Out, path.Base(p.URIs[0]), "download")
	st := store.Active
	if p.StartPaused {
		st = store.Paused
	}
	x := s.newJob(name, 200_000_000+int64(seed(name)%1_500_000_000), st)
	at := s.now()
	x.j.URIs, x.j.Dir, x.j.CreatedAt, x.j.StartedAt = p.URIs, cmp.Or(p.Dir, dir), at, &at
	x.conns = 4
	s.jobs = append(s.jobs, x)
	s.emit("job.added", x.j)
	return s.view(x.j), nil
}

// set moves the jobs ids from any state in from to st. A roadmap feature stays queued.
func (s *Sim) set(ids []string, st store.State, from ...store.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if x := s.find(id); x != nil && slices.Contains(from, x.j.State) && !x.roadmap() {
			x.free = true
			x.j.State, x.j.ErrorKind, x.j.ErrorCode, x.j.ErrorMsg = st, nil, nil, nil
			s.emit("job.updated", x.j)
		}
	}
	return nil
}

func (s *Sim) Pause(_ context.Context, ids ...string) error {
	return s.set(ids, store.Paused, store.Active, store.Queued, store.RetryWait)
}

func (s *Sim) Resume(_ context.Context, ids ...string) error {
	return s.set(ids, store.Active, store.Paused, store.Queued, store.Error, store.RetryWait)
}

func (s *Sim) all(st store.State, from ...store.State) error {
	s.mu.Lock()
	ids := make([]string, len(s.jobs))
	for i, x := range s.jobs {
		ids[i] = x.j.ID
	}
	s.mu.Unlock()
	return s.set(ids, st, from...)
}

func (s *Sim) PauseAll(context.Context) error {
	return s.all(store.Paused, store.Active, store.Queued, store.RetryWait)
}

func (s *Sim) ResumeAll(context.Context) error {
	return s.all(store.Active, store.Paused)
}

func (s *Sim) Remove(_ context.Context, ids []string, _ bool) (string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	tok := fmt.Sprintf("undo-%d", s.seq)
	s.jobs = slices.DeleteFunc(s.jobs, func(x *job) bool {
		if !slices.Contains(ids, x.j.ID) {
			return false
		}
		x.free = true
		s.removed[tok] = append(s.removed[tok], x)
		s.emit("job.removed", x.j)
		return true
	})
	return tok, nil, nil
}

func (s *Sim) Undo(_ context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.removed[token] {
		s.jobs = append(s.jobs, x)
		s.emit("job.added", x.j)
	}
	delete(s.removed, token)
	return nil
}

func (s *Sim) Details(_ context.Context, id string, cells int) (daemon.Details, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.find(id)
	if x == nil {
		return daemon.Details{}, store.ErrNotFound
	}
	j := x.j
	d := daemon.Details{Job: s.view(j), Pieces: len(x.pieces),
		Segments: daemon.Segments(bitfield(x.pieces), len(x.pieces), cells),
		Files:    []daemon.DetailFile{{Path: path.Join(j.Dir, j.Name), Length: *j.TotalBytes, Done: *j.DoneBytes, Selected: true}},
		Events:   []daemon.DetailEvent{{At: j.CreatedAt, Kind: "added"}}}
	if j.Staged { // the daemon's staging folder: <dir>/.laria/<id>
		d.Files[0].Path = path.Join(j.Dir, ".laria", j.ID, j.Name)
	}
	if j.State == store.Active || j.State == store.Done {
		for range x.conns {
			d.Servers = append(d.Servers, j.URIs...)
		}
	}
	if j.Kind == "torrent" || j.Kind == "magnet" {
		d.Peers = 2
		d.PeerList = []daemon.DetailPeer{
			{Addr: "203.0.113.7:51413", Client: "qBittorrent", Down: 1800 << 10, Up: 90 << 10, Progress: 64},
			{Addr: "198.51.100.23:6881", Client: "Transmission", Down: 600 << 10, Progress: 100, Seeder: true},
		}
		d.Trackers = [][]string{{"https://tracker.example.org"}}
		d.DHT = true
	}
	if j.StartedAt != nil {
		d.Events = append(d.Events, daemon.DetailEvent{At: *j.StartedAt, Kind: "started"})
	}
	if j.FinishedAt != nil {
		d.Events = append(d.Events, daemon.DetailEvent{At: *j.FinishedAt, Kind: "finished"})
	}
	return d, nil
}

// bitfield is pieces as aria2 reports them: hex, high bit first.
func bitfield(pieces []bool) string {
	b := make([]byte, (len(pieces)+7)/8)
	for i, p := range pieces {
		if p {
			b[i/8] |= 0x80 >> (i % 8)
		}
	}
	return fmt.Sprintf("%x", b)
}

func (s *Sim) Refresh(_ context.Context, id, uri string) (*store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.find(id)
	if x == nil {
		return nil, store.ErrNotFound
	}
	x.free = true
	x.j.URIs = []string{uri}
	if x.j.State == store.Error {
		x.j.State, x.j.ErrorKind, x.j.ErrorCode, x.j.ErrorMsg = store.Active, nil, nil, nil
	}
	s.emit("job.updated", x.j)
	return s.view(x.j), nil
}

func (s *Sim) SetLimit(_ context.Context, id string, down, up int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.find(id); x != nil {
		x.free = true
		x.j.LimitDown, x.j.LimitUp = down, up
		s.emit("job.updated", x.j)
	}
	return nil
}

func (s *Sim) SetSeedLimits(_ context.Context, ids []string, ratio *float64, minutes *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		x := s.find(id)
		if x == nil {
			continue
		}
		o := maps.Clone(x.j.Options)
		if o == nil {
			o = map[string]string{}
		}
		if ratio != nil {
			o["seed-ratio"] = strconv.FormatFloat(*ratio, 'f', -1, 64)
		}
		if minutes != nil {
			o["seed-time"] = strconv.Itoa(*minutes)
		}
		x.free = true
		x.j.Options = o
		s.emit("job.updated", x.j)
	}
	return nil
}

// Move reorders the waiting jobs the four ways the daemon does: to the
// top, up one, down one or to the bottom. Several ids keep their relative
// order.
func (s *Sim) Move(_ context.Context, ids []string, to string) (daemon.MoveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := daemon.MoveResult{Skipped: []string{}}
	pick := map[string]bool{}
	for _, id := range ids {
		if x := s.find(id); x != nil && rank(x.j.State) == 2 && !pick[id] {
			pick[id] = true
		} else {
			res.Skipped = append(res.Skipped, id)
		}
	}
	if len(pick) == 0 {
		return res, nil
	}
	var wait []int // s.jobs indexes of the waiting jobs, in list order
	for i, x := range s.jobs {
		if rank(x.j.State) == 2 {
			wait = append(wait, i)
		}
	}
	swap := func(a, b int) { wait[a], wait[b] = wait[b], wait[a] }
	slots := slices.Clone(wait) // the waiting slots, in their old order
	switch to {
	case "top", "bottom":
		var picked, rest []int
		for _, i := range wait {
			if pick[s.jobs[i].j.ID] {
				picked = append(picked, i)
			} else {
				rest = append(rest, i)
			}
		}
		if to == "top" {
			wait = append(picked, rest...)
		} else {
			wait = append(rest, picked...)
		}
	case "up":
		for k := 1; k < len(wait); k++ {
			if pick[s.jobs[wait[k]].j.ID] && !pick[s.jobs[wait[k-1]].j.ID] {
				swap(k, k-1)
			}
		}
	case "down":
		for k := len(wait) - 2; k >= 0; k-- {
			if pick[s.jobs[wait[k]].j.ID] && !pick[s.jobs[wait[k+1]].j.ID] {
				swap(k, k+1)
			}
		}
	}
	// Put the waiting jobs back in their slots, in the new order.
	reordered := make([]*job, len(wait))
	for k, i := range wait {
		reordered[k] = s.jobs[i]
	}
	for k := range wait {
		s.jobs[slots[k]] = reordered[k]
	}
	for _, id := range ids {
		if pick[id] {
			res.Moved = append(res.Moved, id)
			s.emit("job.updated", s.find(id).j)
		}
	}
	return res, nil
}

func (s *Sim) SetFirstLast(_ context.Context, ids []string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		x := s.find(id)
		if x == nil {
			continue
		}
		o := maps.Clone(x.j.Options)
		if o == nil {
			o = map[string]string{}
		}
		if on {
			o["bt-prioritize-piece"] = "head,tail"
		} else {
			delete(o, "bt-prioritize-piece")
		}
		x.free = true
		x.j.Options = o
		s.emit("job.updated", x.j)
	}
	return nil
}

func (s *Sim) RestartEngine(context.Context) error          { return nil }
func (s *Sim) StopSeeding(context.Context, ...string) error { return nil }

func (s *Sim) Search(ctx context.Context, query string, limit, offset int) ([]*store.Job, error) {
	snap, _ := s.List(ctx, true, 0)
	out := slices.DeleteFunc(snap.Jobs, func(j *store.Job) bool {
		return !strings.Contains(strings.ToLower(j.Name), strings.ToLower(query))
	})
	out = out[min(offset, len(out)):]
	if limit > 0 {
		out = out[:min(limit, len(out))]
	}
	return out, nil
}

func (s *Sim) ConfigList(context.Context) ([]ipc.ConfigEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, entries, _, err := config.Load("", nil, nil, nil)
	if err != nil {
		return nil, err
	}
	out := make([]ipc.ConfigEntry, 0, len(entries))
	for _, e := range entries {
		val, src := e.Value, e.Source.String() // shortcut: a set value is sent as a string, whatever the entry holds
		if v, ok := s.cfg[e.Key]; ok {
			val, src = v, config.SourceOverride.String()
		}
		out = append(out, ipc.ConfigEntry{Key: e.Key, Value: val, Source: src, Live: e.Live, Help: e.Help, Enum: e.Enum})
	}
	return out, nil
}

// ConfigSet and ConfigReset keep values in memory only.
func (s *Sim) ConfigSet(_ context.Context, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg[key] = value
	s.event(daemon.Event{Type: daemon.EvConfigChanged})
	return nil
}

func (s *Sim) ConfigReset(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cfg, key)
	s.event(daemon.Event{Type: daemon.EvConfigChanged})
	return nil
}

func (s *Sim) Close() error { return nil }
