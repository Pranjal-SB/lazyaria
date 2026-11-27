package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// reloadTo makes o.Reload return a copy of o's settings changed by edit.
func reloadTo(o *Options, edit func(s *config.Settings)) {
	base := *o.Settings
	o.Reload = func(context.Context, Daemon) (*config.Settings, error) {
		s := base
		edit(&s)
		return &s, nil
	}
}

func configChanged(d *fakeDaemon) { d.ev <- daemon.Event{Type: daemon.EvConfigChanged} }

func TestConfigChangedReloadsGlyphs(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := options(t, d)
	reloadTo(&o, func(s *config.Settings) { s.UI.Glyphs = "ascii" })
	u := startTUI(t, o, 100, 30)
	u.waitFor(t, unicodeGlyphs.border.TopLeft)
	configChanged(d)
	u.waitFor(t, asciiGlyphs.border.TopLeft+asciiGlyphs.border.Top)
	if v := u.quit(t).View().Content; strings.Contains(v, unicodeGlyphs.border.TopLeft) {
		t.Fatalf("unicode borders after switching to ascii:\n%s", v)
	}
}

func TestReloadErrorKeepsOld(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := options(t, d)
	o.Reload = func(context.Context, Daemon) (*config.Settings, error) {
		return nil, errors.New("config.toml: bad value")
	}
	u := startTUI(t, o, 100, 30)
	u.waitFor(t, "a.iso")
	configChanged(d)
	u.waitFor(t, "config.toml: bad value")
	m := u.quit(t)
	if m.o.Settings != o.Settings || !strings.Contains(m.View().Content, unicodeGlyphs.border.TopLeft) {
		t.Fatal("a failed reload replaced the settings")
	}
}

// The TUI only reads settings when they change; writing one back would
// publish another change, and so on for ever.
func TestConfigChangedNoLoop(t *testing.T) {
	d := newFakeDaemon(job(1, "a.iso", store.Active))
	o := options(t, d)
	reloaded := make(chan struct{}, 4)
	base := *o.Settings
	o.Reload = func(context.Context, Daemon) (*config.Settings, error) {
		s := base
		s.UI.Glyphs = "ascii"
		reloaded <- struct{}{}
		return &s, nil
	}
	u := startTUI(t, o, 100, 30)
	u.waitFor(t, "a.iso")
	configChanged(d)
	<-reloaded
	u.waitFor(t, asciiGlyphs.border.TopLeft+asciiGlyphs.border.Top)
	u.quit(t)
	for _, c := range d.called() {
		if strings.HasPrefix(c, "config set") || strings.HasPrefix(c, "config reset") {
			t.Fatalf("the TUI answered a change with %q", c)
		}
	}
	if len(reloaded) != 0 {
		t.Fatalf("one change reloaded %d more times", len(reloaded))
	}
}

// limitSpy records the history limit of every List call.
type limitSpy struct {
	*fakeDaemon
	mu     sync.Mutex
	limits []int
}

func (s *limitSpy) List(ctx context.Context, h bool, limit int, ids ...string) (ipc.SnapshotResult, error) {
	s.mu.Lock()
	s.limits = append(s.limits, limit)
	s.mu.Unlock()
	return s.fakeDaemon.List(ctx, h, limit, ids...)
}

func (s *limitSpy) seen(limit int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.limits, limit)
}

func TestListLimitChangeRefetches(t *testing.T) {
	d := &limitSpy{fakeDaemon: newFakeDaemon(job(1, "a.iso", store.Active))}
	o := options(t, d)
	reloadTo(&o, func(s *config.Settings) { s.History.ListLimit = 777 })
	u := startTUI(t, o, 100, 30)
	u.waitFor(t, "a.iso")
	configChanged(d.fakeDaemon)
	waitFor(t, "a List with the new limit", func() bool { return d.seen(777) })
	u.quit(t)
}
