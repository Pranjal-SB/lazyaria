package cli

import (
	"context"
	"os"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// Update timing. End-to-end builds shorten them (update_e2e.go).
var (
	updateFirst = time.Minute    // the first look, after the daemon starts
	updateEvery = 24 * time.Hour // between checks
	updateRetry = time.Hour      // after a failed check
	updatePoll  = time.Minute    // while an install waits for downloads to end
)

func (d *daemonProc) updateState() string { return update.StatePath(d.paths.StateDir) }

// updates checks for a newer release when updates.check is on and installs
// it when updates.auto allows, once nothing is downloading. It runs until
// ctx ends or it has asked for the upgrade hand-off.
func (d *daemonProc) updates(ctx context.Context) {
	c := update.New()
	timer := time.NewTimer(updateFirst)
	defer timer.Stop()
	for first := true; ; first = false {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if first { // this version has run for a while: it is good
			update.Settle(d.updateState(), buildinfo.Version)
		}
		next := d.updateOnce(ctx, c)
		if next == 0 {
			return
		}
		timer.Reset(next)
	}
}

// updateOnce checks when a check is due and installs when allowed. It
// returns when to come back, or 0 once the upgrade hand-off is queued.
func (d *daemonProc) updateOnce(ctx context.Context, c *update.Client) time.Duration {
	s := d.cfg.Load()
	if !s.Updates.Check || buildinfo.Version == "dev" {
		return updatePoll // cheap: the setting is live
	}
	st := update.LoadState(d.updateState())
	if due := st.CheckedAt.Add(updateEvery); !time.Now().Before(due) {
		latest, err := c.Latest(ctx)
		if err != nil {
			d.log.Warn("check for a new lazyaria", "err", err)
			return updateRetry
		}
		prev := st.Latest
		st.Latest, st.CheckedAt = latest, time.Now()
		if err := st.Save(d.updateState()); err != nil {
			d.log.Warn("save the update state", "err", err)
		}
		if u := d.updateInfo(); u.Available && latest != prev {
			d.log.Info("a new lazyaria is available", "version", latest)
			d.bus.Publish(daemon.Event{Type: "update.available", Data: updateData(u)})
		}
	}
	next := max(time.Until(st.CheckedAt.Add(updateEvery)), updatePoll)
	u := d.updateInfo()
	if !u.Available || u.Command != "" { // nothing new, or not ours to install
		return next
	}
	n, err := d.st.CountJobs(ctx, store.Active, store.Queued, store.RetryWait)
	if err != nil || n > 0 {
		return updatePoll // never interrupt a download; seeding does not count
	}
	if err := d.selfUpdate(ctx, c, u.Latest); err != nil {
		d.log.Error("install the new lazyaria", "version", u.Latest, "err", err)
		return next
	}
	return 0
}

// selfUpdate installs version over our binary, then switches this daemon
// to it through the upgrade hand-off, which keeps aria2c and its
// downloads running.
func (d *daemonProc) selfUpdate(ctx context.Context, c *update.Client, version string) error {
	// A newer binary is on disk already (`lazyaria update` or a package
	// put it there): switch to it. Installing again would copy it over
	// lazyaria.old and lose the version to go back to.
	if checkUpgrade(ctx) == nil {
		return d.requestUpgrade(ctx)
	}
	exe, err := executable()
	if err != nil {
		return err
	}
	schema := schemaOf(d.paths.DB)
	if err := c.Install(ctx, version, exe); err != nil {
		return err
	}
	if err := update.Installed(d.updateState(), update.ReceiptPath(os.Getenv), buildinfo.Version, version, schema); err != nil {
		return err
	}
	d.log.Info("installed a new lazyaria", "version", version, "old", update.OldPath(exe))
	d.bus.Publish(daemon.Event{Type: "update.installed", Data: updateData(ipc.Update{Installed: version, NotesURL: c.NotesURL(version)})})
	return d.requestUpgrade(ctx)
}

// requestUpgrade queues the hand-off to the binary at our path, if it is newer.
func (d *daemonProc) requestUpgrade(ctx context.Context) error {
	if err := checkUpgrade(ctx); err != nil {
		d.log.Warn("upgrade refused", "err", err)
		return err
	}
	select {
	case d.upgradeReq <- struct{}{}:
	default:
	}
	return nil
}

// requestStop queues a clean exit and tells subscribers it is coming.
func (d *daemonProc) requestStop() {
	d.bus.Publish(daemon.Event{Type: daemon.EvStopping})
	select {
	case d.stopReq <- struct{}{}:
	default:
	}
}

// updateInfo is what status reports about releases.
func (d *daemonProc) updateInfo() ipc.Update {
	st := update.LoadState(d.updateState())
	c := update.New()
	u := ipc.Update{Latest: st.Latest}
	if st.Installed != "" && st.Installed == buildinfo.Version {
		u.Installed, u.NotesURL = st.Installed, c.NotesURL(st.Installed)
	}
	if buildinfo.Version == "dev" || st.Latest == "" || st.IsBad(st.Latest) || !ipc.Older(buildinfo.Version, st.Latest) {
		return u
	}
	u.Available, u.NotesURL = true, c.NotesURL(st.Latest)
	exe, _ := executable()
	if why := update.Eligible(buildinfo.Source, exe, update.ReceiptPath(os.Getenv)); why != "" {
		u.Command = update.Hint(buildinfo.Source, exe)
	} else if !d.cfg.Load().Updates.Auto {
		u.Command = Prog + " update"
	}
	return u
}

func updateData(u ipc.Update) map[string]any {
	return map[string]any{"latest": u.Latest, "available": u.Available, "installed": u.Installed, "notes_url": u.NotesURL, "command": u.Command}
}
