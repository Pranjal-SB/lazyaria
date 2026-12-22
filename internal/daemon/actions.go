package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/engine"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// each runs fn for every id under the manager lock and joins the errors.
// Once the engine is down or stops answering, the remaining jobs are
// skipped rather than each waiting out the same failure.
func (m *Manager) each(ctx context.Context, ids []string, fn func(context.Context, *store.Job) error) error {
	ctx = context.WithoutCancel(ctx) // see Add
	m.mu.Lock()
	defer m.mu.Unlock()
	var errs []error
	var down error
	for _, id := range ids {
		if down != nil {
			errs = append(errs, fmt.Errorf("job %s: skipped: %w", id, down))
			continue
		}
		j, err := m.st.GetJob(ctx, id)
		if err == nil {
			err = fn(ctx, j)
		}
		if err != nil {
			if bad, ok := errors.AsType[*BadRequestError](err); ok {
				errs = append(errs, bad) // names the job by number already
			} else {
				errs = append(errs, fmt.Errorf("job %s: %w", id, err))
			}
			if engineDown(err) {
				down = err
			}
		}
	}
	return errors.Join(errs...)
}

func (m *Manager) idsIn(ctx context.Context, states ...store.State) ([]string, error) {
	js, err := m.st.ListJobs(ctx, store.Filter{States: states})
	ids := make([]string, len(js))
	for i, j := range js {
		ids[i] = j.ID
	}
	return ids, err
}

// lost reports whether the engine no longer runs ref: unknown, failed or removed.
func (m *Manager) lost(ctx context.Context, ref engine.EngineRef) bool {
	sts, err := m.e.Status(ctx, []engine.EngineRef{ref})
	return err == nil && (!sts[0].Known || sts[0].State == "error" || sts[0].State == "removed")
}

func (m *Manager) Pause(ctx context.Context, ids []string) error { return m.each(ctx, ids, m.pause) }

func (m *Manager) Resume(ctx context.Context, ids []string) error { return m.each(ctx, ids, m.resume) }

func (m *Manager) PauseAll(ctx context.Context) error {
	ids, err := m.idsIn(ctx, store.Queued, store.Active, store.RetryWait)
	if err != nil {
		return err
	}
	return m.Pause(ctx, ids)
}

func (m *Manager) ResumeAll(ctx context.Context) error {
	ids, err := m.idsIn(ctx, store.Paused)
	if err != nil {
		return err
	}
	return m.Resume(ctx, ids)
}

func (m *Manager) pause(ctx context.Context, j *store.Job) error {
	switch j.State {
	case store.Active, store.Queued:
		// A held job aria2 never started is only a database write.
		if j.EngineRef != nil && (j.State == store.Active || m.released[j.ID]) {
			if err := m.e.Pause(ctx, refOf(j)); err != nil && !m.lost(ctx, refOf(j)) {
				return err
			}
		}
		delete(m.released, j.ID)
	case store.RetryWait:
		m.cancelRetry(j.ID)
	default:
		return nil
	}
	it, seen := m.prog.last(j.ID)
	m.to(ctx, j, store.Paused, "", func(x *store.Job) {
		x.RetryAt = nil
		if seen {
			setDone(x, it.Done)
		}
	})
	return nil
}

// resume continues a paused job, or retries a failed one by adding it again.
func (m *Manager) resume(ctx context.Context, j *store.Job) error {
	switch j.State {
	case store.Paused:
		if j.EngineRef != nil {
			// Back in line: the scheduler starts it, and re-adds it held
			// when aria2 no longer knows it.
			m.to(ctx, j, store.Queued, "", nil)
			return nil
		}
	case store.Queued:
		if j.EngineRef != nil {
			return nil
		}
	case store.Error, store.RetryWait:
	default:
		return nil
	}
	if _, err := m.readd(ctx, j, store.Queued, "resumed"); err != nil {
		return err // a pending retry timer stays armed
	}
	m.cancelRetry(j.ID)
	return nil
}

// warnRestarted names the old file a download left behind when it started
// over (see engine.Engine.Resume).
func (m *Manager) warnRestarted(id, path string) {
	if path != "" {
		m.log.Warn("the .aria2 control file is gone, so the download starts over under a new name; the old file is unfinished and can be deleted", "job", id, "path", path)
	}
}

// RefreshURI points a job at a new link, keeping what it has downloaded,
// and clears its error.
func (m *Manager) RefreshURI(ctx context.Context, id, uri string) (*store.Job, error) {
	return m.refresh(ctx, id, uri, nil, "")
}

// refresh is RefreshURI that also replaces the options in set ("" deletes
// one) and puts detail on the job's refreshed event.
func (m *Manager) refresh(ctx context.Context, id, uri string, set map[string]string, detail string) (*store.Job, error) {
	if err := CheckLink(uri); err != nil {
		return nil, &BadRequestError{err}
	}
	ctx = context.WithoutCancel(ctx) // see Add
	m.mu.Lock()
	defer m.mu.Unlock()
	j, err := m.st.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case j.State == store.Done || j.State == store.Seeding:
		return nil, &BadRequestError{engine.ErrAlreadyComplete}
	case j.State == store.Removed:
		return nil, &BadRequestError{errors.New("the job was removed; add the link again")}
	case j.Kind == "torrent" || j.Kind == "magnet":
		return nil, &BadRequestError{engine.ErrNotSupported}
	case legacy(j):
		return nil, &BadRequestError{errors.New(legacyMsg(j))}
	}
	opts := maps.Clone(j.Options)
	clean := engine.SplitAuth([]string{uri}, "", "", opts)[0]
	for k, v := range set {
		if v == "" {
			delete(opts, k)
		} else {
			opts[k] = v
		}
	}
	newRef := ""
	if j.EngineRef != nil {
		r, restarted, err := m.e.ChangeURI(ctx, refOf(j), uri, engineOptions(set))
		if err != nil && !m.lost(ctx, refOf(j)) {
			return nil, err
		}
		m.warnRestarted(id, restarted)
		if err != nil {
			// A paused download is removed before its re-add, which can
			// fail. The new link is saved either way; the job is added
			// again below, or on resume or reconcile when paused.
			m.log.Warn("refresh: the engine dropped the download; adding it again from the new link", "job", id, "err", err)
		}
		newRef = string(r) // "" when the engine lost it: re-added below
	}
	m.cancelRetry(id)
	stopped := j.State == store.Error || j.State == store.RetryWait
	j, err = m.change(ctx, id, "refreshed", detail, func(x *store.Job) {
		x.URIs, x.Options = []string{clean}, opts
		if v, ok := set["referer"]; ok {
			x.Referrer = nil
			if v != "" {
				x.Referrer = &v
			}
		}
		if x.Out == nil && x.Name != "" && x.Name != "download" {
			// The job keeps the name it shows, not one from the new link.
			// "download" is the placeholder before a metalink or torrent
			// names its files, not a name.
			name := x.Name
			x.Out = &name
		}
		if newRef == "" {
			return
		}
		x.EngineRef = &newRef
		if stopped {
			x.State, x.RetryAt, x.RetryCount = store.Queued, nil, 0
			x.ErrorKind, x.ErrorCode, x.ErrorMsg = nil, nil, nil
		}
	})
	if err != nil || newRef != "" || j.State == store.Paused {
		return j, err
	}
	j2, err := m.readd(ctx, j, store.Queued, "readded")
	if err != nil && !errors.Is(err, errDirMissing) && j.State == store.RetryWait {
		m.armRetry(j) // the engine call failed; keep the scheduled retry
	}
	return j2, err
}

// CheckLink accepts the links a refresh may use: http(s), ftp or sftp,
// parseable, under 8 KiB.
func CheckLink(raw string) error {
	invalid := errors.New("the new link is not a valid URL under 8 KiB; paste the full download link")
	u, err := url.Parse(raw)
	if len(raw) >= 8<<10 || err != nil || u.Scheme == "" {
		return invalid
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ftp", "sftp":
		if u.Host == "" {
			return invalid
		}
		return nil
	case "magnet":
		return errors.New("torrents and magnets cannot be refreshed; refresh takes an http(s), ftp or sftp link")
	}
	return fmt.Errorf("links with scheme %q cannot be used; refresh takes an http(s), ftp or sftp link", u.Scheme)
}

// SetLimit sets a job's speed limits in bytes/s, or the global ones when
// id is empty. 0 means unlimited.
func (m *Manager) SetLimit(ctx context.Context, id string, down, up int64) error {
	if down < 0 || up < 0 {
		return &BadRequestError{errors.New("speed limits cannot be negative; use 0 for unlimited")}
	}
	if id == "" {
		return m.e.SetGlobalLimit(context.WithoutCancel(ctx), down, up)
	}
	return m.each(ctx, []string{id}, func(ctx context.Context, j *store.Job) error {
		if j.EngineRef != nil && running(j.State) {
			if err := m.e.SetLimit(ctx, refOf(j), down, up); err != nil && !m.lost(ctx, refOf(j)) {
				return err
			}
		}
		opts := maps.Clone(j.Options)
		for k, v := range map[string]int64{"max-download-limit": down, "max-upload-limit": up} {
			delete(opts, k)
			if v > 0 {
				opts[k] = strconv.FormatInt(v, 10)
			}
		}
		_, err := m.change(ctx, j.ID, "limit", fmt.Sprintf("down=%d up=%d", down, up), func(x *store.Job) {
			x.LimitDown, x.LimitUp, x.Options = down, up, opts
		})
		return err
	})
}

// SetSeedLimits sets when torrents stop seeding: at share ratio ratio, after
// minutes, or both (nil leaves one as it is). Minutes 0 means no seeding,
// ratio 0 no ratio target. The values go to aria2 at once, also while a
// torrent downloads: aria2 decides at completion whether to seed.
func (m *Manager) SetSeedLimits(ctx context.Context, ids []string, ratio *float64, minutes *int) error {
	if ratio == nil && minutes == nil {
		return &BadRequestError{errors.New("give --ratio, --minutes or both")}
	}
	if ratio != nil && *ratio < 0 || minutes != nil && *minutes < 0 {
		return &BadRequestError{errors.New("the seeding ratio and minutes cannot be negative")}
	}
	set := map[string]string{}
	var parts []string
	if ratio != nil {
		set["seed-ratio"] = strconv.FormatFloat(*ratio, 'f', -1, 64)
		parts = append(parts, "ratio="+set["seed-ratio"])
	}
	if minutes != nil {
		set["seed-time"] = strconv.Itoa(*minutes)
		parts = append(parts, "minutes="+set["seed-time"])
	}
	detail := strings.Join(parts, " ")
	return m.each(ctx, ids, func(ctx context.Context, j *store.Job) error {
		if j.Kind != "torrent" && j.Kind != "magnet" {
			return &BadRequestError{fmt.Errorf("#%d is not a torrent", j.Num)}
		}
		if j.State == store.Done || j.State == store.Removed {
			return &BadRequestError{fmt.Errorf("#%d has finished; it no longer seeds", j.Num)}
		}
		changed := map[string]string{}
		for k, v := range set {
			if j.Options[k] != v {
				changed[k] = v
			}
		}
		if len(changed) == 0 {
			return nil
		}
		if j.EngineRef != nil && running(j.State) {
			if err := m.e.SetOptions(ctx, refOf(j), changed); err != nil && !m.lost(ctx, refOf(j)) {
				return err
			}
		}
		opts := maps.Clone(j.Options)
		if opts == nil {
			opts = map[string]string{}
		}
		maps.Copy(opts, changed)
		_, err := m.change(ctx, j.ID, "seed-limits", detail, func(x *store.Job) { x.Options = opts })
		return err
	})
}

// firstLastValue is aria2's bt-prioritize-piece for first and last pieces first.
const firstLastValue = "head,tail"

// SetFirstLast turns first and last pieces first on or off for torrents
// that are still downloading, so a video can be previewed. aria2 restarts
// the job inside itself for a moment; the gid and the progress stay.
func (m *Manager) SetFirstLast(ctx context.Context, ids []string, on bool) error {
	v, detail := "", "off"
	if on {
		v, detail = firstLastValue, "on"
	}
	return m.each(ctx, ids, func(ctx context.Context, j *store.Job) error {
		if j.Kind != "torrent" && j.Kind != "magnet" {
			return &BadRequestError{fmt.Errorf("#%d is not a torrent", j.Num)}
		}
		if j.State == store.Seeding || j.State == store.Done || j.State == store.Removed {
			return &BadRequestError{fmt.Errorf("#%d has finished downloading", j.Num)}
		}
		if j.Options["bt-prioritize-piece"] == v {
			return nil
		}
		if j.EngineRef != nil && running(j.State) {
			if err := m.e.SetOptions(ctx, refOf(j), map[string]string{"bt-prioritize-piece": v}); err != nil && !m.lost(ctx, refOf(j)) {
				return err
			}
		}
		opts := maps.Clone(j.Options)
		if opts == nil {
			opts = map[string]string{}
		}
		if v == "" {
			delete(opts, "bt-prioritize-piece")
		} else {
			opts["bt-prioritize-piece"] = v
		}
		_, err := m.change(ctx, j.ID, "first-last", detail, func(x *store.Job) { x.Options = opts })
		return err
	})
}

// torrentOptions are the per-torrent options a followed download must
// carry: those the row has, never a blank for one it lacks.
func torrentOptions(j *store.Job) map[string]string {
	o := map[string]string{}
	for _, k := range []string{"seed-ratio", "seed-time", "bt-prioritize-piece"} {
		if v, ok := j.Options[k]; ok {
			o[k] = v
		}
	}
	return o
}

// torrentDefaults is opts plus the options newJob gives a torrent, for a
// link job that turns out to be one.
func (m *Manager) torrentDefaults(opts map[string]string) map[string]string {
	opts = maps.Clone(opts)
	if opts == nil {
		opts = map[string]string{}
	}
	bt := m.s.Load().BT
	setDefault(opts, "seed-time", strconv.Itoa(bt.SeedMinutes))
	setDefault(opts, "seed-ratio", strconv.FormatFloat(bt.SeedRatio, 'f', -1, 64))
	if bt.FirstLastPieces {
		setDefault(opts, "bt-prioritize-piece", firstLastValue)
	}
	return opts
}

// StopSeeding ends seeding early; the job is done.
func (m *Manager) StopSeeding(ctx context.Context, ids []string) error {
	return m.each(ctx, ids, func(ctx context.Context, j *store.Job) error {
		if j.State != store.Seeding {
			return nil
		}
		if err := m.e.Remove(ctx, refOf(j)); err != nil {
			return err
		}
		m.endSeeding(ctx, j, "seeding stopped")
		return nil
	})
}
