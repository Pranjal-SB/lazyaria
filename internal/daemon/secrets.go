package daemon

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// SecretOptions are job options whose values must never leave the daemon or
// outlive the job: headers can carry Authorization or Cookie. The wire
// redaction uses the same list.
var SecretOptions = []string{"header", "http-passwd", "ftp-passwd", "cookies"}

func hasSecrets(j *store.Job) bool {
	return slices.ContainsFunc(SecretOptions, func(k string) bool { _, ok := j.Options[k]; return ok })
}

// dropSecrets removes the secret options from x. Callers run it in the same
// write that marks the job done, so no reader ever sees a done job with them.
// A removed job keeps them while an undo can still bring it back; purge
// scrubs those later.
func dropSecrets(x *store.Job) {
	if !hasSecrets(x) {
		return
	}
	x.Options = maps.Clone(x.Options)
	for _, k := range SecretOptions {
		delete(x.Options, k)
	}
}

// finished runs once a job is done: it stamps the origin and, when the done
// write dropped secrets, checkpoints the WAL so they leave the disk too.
func (m *Manager) finished(ctx context.Context, j *store.Job, hadSecrets bool) *store.Job {
	m.stampOrigin(ctx, j)
	if hadSecrets {
		if err := m.st.Checkpoint(ctx); err != nil {
			m.log.Warn("checkpoint after dropping credentials", "err", err)
		}
	}
	return j
}

// scrubSecrets clears the secrets of finished jobs and of jobs removed
// longer ago than the undo window.
func (m *Manager) scrubSecrets(ctx context.Context) {
	undo := time.Duration(m.s.Load().Remove.UndoSeconds) * time.Second
	n, err := m.st.ScrubSecrets(ctx, SecretOptions, m.now().Add(-undo))
	if err != nil {
		m.log.Warn("scrub stored credentials", "err", err)
	} else if n > 0 {
		m.log.Info("scrubbed stored credentials", "count", n)
	}
}

// scrubRemoved drops the secret options of these jobs if they are still
// removed (an undone job needs them). Under m.mu.
func (m *Manager) scrubRemoved(ctx context.Context, ids []string) {
	for _, id := range ids {
		_, err := m.st.UpdateJob(ctx, id, func(x *store.Job) error {
			if x.State != store.Removed {
				return nil
			}
			x.Options = maps.Clone(x.Options)
			for _, k := range SecretOptions {
				delete(x.Options, k)
			}
			return nil
		})
		if err != nil {
			m.log.Warn("drop stored credentials of a removed job", "job", id, "err", err)
		}
	}
	if err := m.st.Checkpoint(ctx); err != nil {
		m.log.Warn("checkpoint after dropping credentials", "err", err)
	}
}
