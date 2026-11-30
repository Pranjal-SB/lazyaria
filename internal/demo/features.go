package demo

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/supervisor"
)

// Feature is one website section as the simulated daemon sees it: a file
// that downloads while its section scrolls past.
type Feature struct {
	File      string `json:"file"`
	Title     string `json:"title"`
	Beat      string `json:"beat"`
	Status    string `json:"status"` // released or waiting
	Milestone string `json:"milestone"`
	Docs      string `json:"docs"`
	Size      int64  `json:"size"`
	Order     int    `json:"order"`
}

const (
	statusReleased = "released"
	statusWaiting  = "waiting"
	heroFile       = "hero"
)

var beatKinds = []string{"plain", "connections", "expired", "crash", "staging", "shell"}

// LoadFeatures reads the feature list, refusing entries the beats cannot play.
func LoadFeatures(r io.Reader) ([]Feature, error) {
	var fs []Feature
	if err := json.NewDecoder(r).Decode(&fs); err != nil {
		return nil, fmt.Errorf("read features: %w", err)
	}
	seen := map[string]bool{}
	for i, f := range fs {
		switch {
		case f.File == "":
			return nil, fmt.Errorf("feature %d has no file", i)
		case seen[f.File]:
			return nil, fmt.Errorf("feature %q: the file appears twice", f.File)
		case !slices.Contains(beatKinds, f.Beat):
			return nil, fmt.Errorf("feature %q: unknown beat %q", f.File, f.Beat)
		case f.Status != statusReleased && f.Status != statusWaiting:
			return nil, fmt.Errorf("feature %q: unknown status %q", f.File, f.Status)
		case f.Size <= 0:
			return nil, fmt.Errorf("feature %q: size must be above 0", f.File)
		}
		seen[f.File] = true
	}
	return fs, nil
}

// Load replaces every job: the hero first, then the features in Order.
// Released features wait in the queue until their beat starts them;
// waiting ones show their milestone and are never started.
func (s *Sim) Load(fs []Feature) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := slices.Clone(fs)
	slices.SortStableFunc(all, func(a, b Feature) int { return a.Order - b.Order })
	s.jobs, s.removed, s.num, s.selected = nil, map[string][]*job{}, 0, ""
	s.engine = supervisor.PhaseReady
	for _, f := range slices.Concat([]Feature{{File: heroFile, Beat: "plain", Status: statusReleased, Size: 1_420_000_000}}, all) {
		f := f
		x := s.newJob(f.File, f.Size, store.Queued)
		x.feat = &f
		s.jobs = append(s.jobs, x)
	}
	s.event(daemon.Event{Type: "resync_required"})
}

func (s *Sim) newJob(name string, size int64, st store.State) *job {
	s.num++
	total, done := size, int64(0)
	j := &store.Job{ID: fmt.Sprintf("demo-%d", s.num), Num: s.num, Kind: "uri", Engine: "aria2", State: st,
		Name: name, URIs: []string{baseURL(name)}, Dir: dir, TotalBytes: &total, DoneBytes: &done,
		Queue: "default", CreatedAt: s.now().Add(-time.Duration(1000-s.num) * time.Second)}
	return newPieces(&job{j: j, speed: speedFor(name)})
}
