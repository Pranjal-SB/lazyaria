package ipc

import (
	"context"

	"github.com/creachadair/jrpc2"
	"github.com/creachadair/jrpc2/handler"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

type empty struct{}

// methods maps every protocol method onto the Handler. Errors go through
// toWire and every job that leaves goes through redact.
func (c *conn) methods() handler.Map {
	h := c.s.h
	ok := func(err error) (empty, error) { return empty{}, toWire(err) }
	return c.gate(handler.Map{
		"hello": handler.New(func(ctx context.Context, p HelloParams) (HelloResult, error) {
			if p.Role != "" && p.Role != RoleCapture {
				return HelloResult{}, jrpc2.Errorf(jrpc2.InvalidParams, "unknown role %q", p.Role)
			}
			if p.Role == RoleCapture && !c.setCapture() {
				return HelloResult{}, jrpc2.Errorf(CodeForbidden, "%s", ErrForbidden)
			}
			r, err := h.Hello(ctx, p)
			return r, toWire(err)
		}),
		"daemon.status": handler.New(func(ctx context.Context) (Status, error) {
			r, err := h.Status(ctx)
			return r, toWire(err)
		}),
		"daemon.stop":    handler.New(func(ctx context.Context) (empty, error) { return ok(h.Stop(ctx)) }),
		"daemon.upgrade": handler.New(func(ctx context.Context) (empty, error) { return ok(h.Upgrade(ctx)) }),
		"engine.restart": handler.New(func(ctx context.Context) (empty, error) { return ok(h.RestartEngine(ctx)) }),

		"jobs.snapshot": handler.New(func(ctx context.Context, p SnapshotParams) (SnapshotResult, error) {
			r := h.Snapshot(ctx, store.Filter{IncludeHistory: p.IncludeHistory, Limit: p.Limit, IDs: p.IDs, IDPrefixes: p.Prefixes, Nums: p.Nums})
			r.Jobs = redactAll(r.Jobs)
			return r, nil
		}),
		"jobs.subscribe": handler.New(func(_ context.Context, p SubscribeParams) (empty, error) {
			c.subscribe(p.Progress)
			return empty{}, nil
		}),
		"jobs.add": handler.New(func(ctx context.Context, p daemon.AddParams) (JobResult, error) {
			j, err := h.Add(ctx, p)
			return JobResult{Job: redact(j)}, toWire(err)
		}),
		"capture.add": strict(func(ctx context.Context, p daemon.CaptureParams) (daemon.CaptureResult, error) {
			r, err := h.Capture(ctx, p)
			return r, toWire(err)
		}),
		"capture.page": strict(func(ctx context.Context, p daemon.CapturePageParams) (daemon.CaptureResult, error) {
			r, err := h.CapturePage(ctx, p)
			return r, toWire(err)
		}),
		"capture.start": strict(func(ctx context.Context, p CaptureTokenParams) (CaptureItemResult, error) {
			it, err := h.CaptureStart(ctx, p.Token)
			return CaptureItemResult{Item: it}, toWire(err)
		}),
		"capture.undo": strict(func(ctx context.Context, p CaptureTokenParams) (empty, error) {
			return ok(h.CaptureUndo(ctx, p.Token))
		}),
		"capture.status": strict(func(ctx context.Context, p CaptureTokensParams) (CaptureItemsResult, error) {
			its, err := h.CaptureStatus(ctx, p.Tokens)
			if its == nil {
				its = []daemon.CaptureItem{} // [] on the wire, never null
			}
			return CaptureItemsResult{Items: its}, toWire(err)
		}),
		"jobs.pause":        handler.New(func(ctx context.Context, p IDsParams) (empty, error) { return ok(h.Pause(ctx, p.IDs)) }),
		"jobs.resume":       handler.New(func(ctx context.Context, p IDsParams) (empty, error) { return ok(h.Resume(ctx, p.IDs)) }),
		"jobs.stop_seeding": handler.New(func(ctx context.Context, p IDsParams) (empty, error) { return ok(h.StopSeeding(ctx, p.IDs)) }),
		"jobs.pause_all":    handler.New(func(ctx context.Context) (empty, error) { return ok(h.PauseAll(ctx)) }),
		"jobs.resume_all":   handler.New(func(ctx context.Context) (empty, error) { return ok(h.ResumeAll(ctx)) }),
		"jobs.remove": handler.New(func(ctx context.Context, p RemoveParams) (RemoveResult, error) {
			tok, kept, err := h.Remove(ctx, p.IDs, p.DeleteFiles)
			return RemoveResult{UndoToken: tok, Kept: kept}, toWire(err)
		}),
		"jobs.undo": handler.New(func(ctx context.Context, p UndoParams) (empty, error) { return ok(h.Undo(ctx, p.UndoToken)) }),
		"jobs.refresh_uri": handler.New(func(ctx context.Context, p RefreshParams) (JobResult, error) {
			j, err := h.RefreshURI(ctx, p.ID, p.URI)
			return JobResult{Job: redact(j)}, toWire(err)
		}),
		"jobs.set_limit": handler.New(func(ctx context.Context, p LimitParams) (empty, error) {
			return ok(h.SetLimit(ctx, p.ID, p.Down, p.Up))
		}),
		"jobs.set_seed": handler.New(func(ctx context.Context, p SeedParams) (empty, error) {
			return ok(h.SetSeedLimits(ctx, p.IDs, p.Ratio, p.Minutes))
		}),
		"jobs.set_first_last": handler.New(func(ctx context.Context, p FirstLastParams) (empty, error) {
			return ok(h.SetFirstLast(ctx, p.IDs, p.On))
		}),
		"jobs.move": handler.New(func(ctx context.Context, p MoveParams) (daemon.MoveResult, error) {
			r, err := h.Move(ctx, p.IDs, p.To)
			if r.Moved == nil {
				r.Moved = []string{} // [] on the wire, never null
			}
			if r.Skipped == nil {
				r.Skipped = []string{}
			}
			return r, toWire(err)
		}),
		"jobs.details": handler.New(func(ctx context.Context, p DetailsParams) (daemon.Details, error) {
			d, err := h.Details(ctx, p.ID, p.Cells)
			d.Job = redact(d.Job)
			return d, toWire(err)
		}),
		"jobs.search": handler.New(func(ctx context.Context, p SearchParams) (JobsResult, error) {
			js, err := h.Search(ctx, p.Query, p.Limit, p.Offset)
			return JobsResult{Jobs: redactAll(js)}, toWire(err)
		}),

		"config.list": handler.New(func(ctx context.Context) (ConfigListResult, error) {
			es, err := h.ConfigList(ctx)
			r := ConfigListResult{Entries: make([]ConfigEntry, len(es))}
			for i, e := range es {
				r.Entries[i] = wireEntry(e)
			}
			return r, toWire(err)
		}),
		"config.get": handler.New(func(ctx context.Context, p KeyParams) (ConfigEntry, error) {
			es, err := h.ConfigList(ctx)
			if err != nil {
				return ConfigEntry{}, toWire(err)
			}
			for _, e := range es {
				if e.Key == p.Key {
					return wireEntry(e), nil
				}
			}
			return ConfigEntry{}, jrpc2.Errorf(jrpc2.InvalidParams, "unknown setting %q; see `lazyaria config list`", p.Key)
		}),
		"config.set":   handler.New(func(ctx context.Context, p KeyParams) (empty, error) { return ok(h.ConfigSet(ctx, p.Key, p.Value)) }),
		"config.reset": handler.New(func(ctx context.Context, p KeyParams) (empty, error) { return ok(h.ConfigReset(ctx, p.Key)) }),
	})
}

// strict builds a handler that refuses unknown fields. handler.New does
// not, and DisallowUnknownFields on the params type does not reach a struct
// argument; only SetStrict does (jrpc2 still matches keys case-insensitively
// and lets a repeated key win last).
func strict(fn any) jrpc2.Handler {
	fi, err := handler.Check(fn)
	if err != nil {
		panic(err) // a wrong signature is a bug in this file
	}
	return fi.SetStrict(true).Wrap()
}
