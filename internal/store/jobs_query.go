package store

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

func (s *Store) list(ctx context.Context, where string, a []any, limit, offset int) ([]*Job, error) {
	q := `SELECT ` + cols + `, NULL FROM jobs ` + where + ` ` + smartOrder
	if limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		a = append(a, limit, offset)
	}
	rows, err := s.db.QueryContext(ctx, q, a...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) ListJobs(ctx context.Context, f Filter) ([]*Job, error) {
	var conds []string
	var a []any
	if len(f.States) > 0 {
		conds = append(conds, `state IN (`+strings.TrimSuffix(strings.Repeat("?,", len(f.States)), ",")+`)`)
		for _, st := range f.States {
			a = append(a, string(st))
		}
	} else if !f.IncludeHistory {
		conds = append(conds, `state NOT IN ('done','removed')`)
	} else {
		conds = append(conds, `state != 'removed'`)
	}
	if len(f.IDs) > 0 {
		// One JSON parameter: SQLite caps the number of ? at 32766.
		ids, err := json.Marshal(f.IDs)
		if err != nil {
			return nil, err
		}
		conds = append(conds, `id IN (SELECT value FROM json_each(?))`)
		a = append(a, string(ids))
	}
	if len(f.IDPrefixes) > 0 {
		ps, err := json.Marshal(f.IDPrefixes)
		if err != nil {
			return nil, err
		}
		conds = append(conds, `EXISTS (SELECT 1 FROM json_each(?) WHERE substr(jobs.id, 1, length(value)) = value)`)
		a = append(a, string(ps))
	}
	if len(f.Nums) > 0 {
		ns, err := json.Marshal(f.Nums)
		if err != nil {
			return nil, err
		}
		conds = append(conds, `num IN (SELECT value FROM json_each(?))`)
		a = append(a, string(ns))
	}
	if len(f.CaptureTokens) > 0 {
		ts, err := json.Marshal(f.CaptureTokens)
		if err != nil {
			return nil, err
		}
		conds = append(conds, `capture_token IN (SELECT value FROM json_each(?))`)
		a = append(a, string(ts))
	}
	return s.list(ctx, `WHERE `+strings.Join(conds, " AND "), a, f.Limit, f.Offset)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Search matches q against names and URIs, skipping removed jobs.
func (s *Store) Search(ctx context.Context, q string, limit, offset int) ([]*Job, error) {
	pat := `%` + likeEscaper.Replace(q) + `%`
	return s.list(ctx, `WHERE state != 'removed' AND (name LIKE ? ESCAPE '\' OR
		EXISTS (SELECT 1 FROM json_each(jobs.uris) WHERE value LIKE ? ESCAPE '\'))`,
		[]any{pat, pat}, limit, offset)
}

// FindByNormalizedURL returns a live job that has norm among its normalized URIs.
func (s *Store) FindByNormalizedURL(ctx context.Context, norm string) (*Job, error) {
	js, err := s.list(ctx, `WHERE state != 'removed' AND EXISTS
		(SELECT 1 FROM json_each(jobs.norm_uris) WHERE value = ?)`, []any{norm}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(js) == 0 {
		return nil, ErrNotFound
	}
	return js[0], nil
}

// FindByEngineRef returns the unfinished job whose engine download is ref.
func (s *Store) FindByEngineRef(ctx context.Context, ref string) (*Job, error) {
	js, err := s.list(ctx, `WHERE engine_ref = ? AND state NOT IN ('done','removed')`, []any{ref}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(js) == 0 {
		return nil, ErrNotFound
	}
	return js[0], nil
}

// PurgeRemoved hard-deletes soft-removed jobs removed before the cutoff.
func (s *Store) PurgeRemoved(ctx context.Context, before time.Time) (int, error) {
	r, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE state='removed' AND removed_at < ?`, before.UnixMilli())
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	return int(n), err
}

// DeleteJob removes a job row and its events, for an add undone before it
// reached the engine.
func (s *Store) DeleteJob(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE id=?`, id)
	return err
}

// PurgeDone hard-deletes finished jobs that finished before the cutoff.
func (s *Store) PurgeDone(ctx context.Context, before time.Time) (int, error) {
	r, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE state='done' AND finished_at < ?`, before.UnixMilli())
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	return int(n), err
}

// CountByState counts the jobs in each state.
func (s *Store) CountByState(ctx context.Context) (map[State]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT state, COUNT(*) FROM jobs GROUP BY state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[State]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[State(st)] = n
	}
	return out, rows.Err()
}

// CountJobs counts the jobs in any of states. With no states it counts nothing and returns 0.
func (s *Store) CountJobs(ctx context.Context, states ...State) (int, error) {
	if len(states) == 0 {
		return 0, nil
	}
	a := make([]any, len(states))
	for i, st := range states {
		a[i] = string(st)
	}
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE state IN (`+strings.TrimSuffix(strings.Repeat("?,", len(states)), ",")+`)`, a...).Scan(&n)
	return n, err
}

// ScrubSecrets drops the option keys from finished jobs and from jobs
// removed before removedBefore, and returns how many rows changed. When it
// changed any, it checkpoints the WAL so old copies do not linger.
func (s *Store) ScrubSecrets(ctx context.Context, keys []string, removedBefore time.Time) (int, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")
	var a []any
	for _, k := range keys {
		a = append(a, `$."`+k+`"`)
	}
	a = append(a, removedBefore.UnixMilli())
	for _, k := range keys {
		a = append(a, k)
	}
	r, err := s.db.ExecContext(ctx, `UPDATE jobs SET options = json_remove(options, `+ph+`)
		WHERE (state='done' OR (state='removed' AND removed_at < ?))
		AND EXISTS (SELECT 1 FROM json_each(jobs.options) WHERE key IN (`+ph+`))`, a...)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	if err == nil && n > 0 {
		err = s.Checkpoint(ctx)
	}
	return int(n), err
}

// Checkpoint folds the WAL into the database and truncates it.
func (s *Store) Checkpoint(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// FindByNameSize returns the newest job with this name and a known total of
// size bytes in one of states. A size of 0 or less never matches.
func (s *Store) FindByNameSize(ctx context.Context, name string, size int64, states ...State) (*Job, error) {
	if size <= 0 || len(states) == 0 {
		return nil, ErrNotFound
	}
	a := []any{name, size}
	for _, st := range states {
		a = append(a, string(st))
	}
	js, err := s.list(ctx, `WHERE name = ? AND total_bytes = ? AND state IN (`+
		strings.TrimSuffix(strings.Repeat("?,", len(states)), ",")+`)`, a, 0, 0)
	if err != nil {
		return nil, err
	}
	if len(js) == 0 {
		return nil, ErrNotFound
	}
	return slices.MaxFunc(js, func(x, y *Job) int { return x.CreatedAt.Compare(y.CreatedAt) }), nil
}

// PriorityRange is the lowest and highest priority of any row (0, 0 for none).
func (s *Store) PriorityRange(ctx context.Context) (lo, hi int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(min(priority), 0), coalesce(max(priority), 0) FROM jobs`).Scan(&lo, &hi)
	return
}
