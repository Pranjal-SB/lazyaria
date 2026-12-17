// Package ipc is the daemon's JSON-RPC 2.0 interface over a unix socket,
// with server push for job events and progress.
package ipc

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// MaxFrame is the largest message either side accepts, so a broken or
// hostile peer cannot make the other side allocate without limit.
const MaxFrame = 32 << 20

// Push notification methods.
const (
	PushEvent    = "event"
	PushProgress = "progress"
)

// Handler is what the daemon exposes over the socket. The daemon adapts its
// Manager, store and settings to it.
type Handler interface {
	Hello(ctx context.Context, p HelloParams) (HelloResult, error)
	Status(ctx context.Context) (Status, error)
	Upgrade(ctx context.Context) error
	// Stop queues a clean exit, as SIGTERM does; the reply goes out first.
	Stop(ctx context.Context) error
	RestartEngine(ctx context.Context) error

	Add(ctx context.Context, p daemon.AddParams) (*store.Job, error)
	Pause(ctx context.Context, ids []string) error
	Resume(ctx context.Context, ids []string) error
	PauseAll(ctx context.Context) error
	ResumeAll(ctx context.Context) error
	Remove(ctx context.Context, ids []string, deleteFiles bool) (token string, kept []string, err error)
	Undo(ctx context.Context, token string) error
	RefreshURI(ctx context.Context, id, uri string) (*store.Job, error)
	// Move reorders waiting downloads; see daemon.Manager.Move.
	Move(ctx context.Context, ids []string, to string) (daemon.MoveResult, error)
	// Capture adds a download the browser extension sent; only a capture
	// connection may call it.
	Capture(ctx context.Context, p daemon.CaptureParams) (daemon.CaptureResult, error)
	// CapturePage resolves a video page the browser extension sent.
	CapturePage(ctx context.Context, p daemon.CapturePageParams) (daemon.CaptureResult, error)
	CaptureStart(ctx context.Context, token string) (daemon.CaptureItem, error)
	CaptureUndo(ctx context.Context, token string) error
	CaptureStatus(ctx context.Context, tokens []string) ([]daemon.CaptureItem, error)
	SetLimit(ctx context.Context, id string, down, up int64) error
	StopSeeding(ctx context.Context, ids []string) error
	SetSeedLimits(ctx context.Context, ids []string, ratio *float64, minutes *int) error
	SetFirstLast(ctx context.Context, ids []string, on bool) error
	Snapshot(ctx context.Context, f store.Filter) daemon.Snapshot
	Search(ctx context.Context, query string, limit, offset int) ([]*store.Job, error)
	// Details is one job's files, sources, piece map in cells and recent events.
	Details(ctx context.Context, id string, cells int) (daemon.Details, error)

	// Subscribe and SetObservers back jobs.subscribe; n counts clients
	// that asked for progress.
	Subscribe(progress bool) *daemon.Sub
	SetObservers(n int)
	// SetClients reports how many clients are connected; the daemon stays
	// up while any are.
	SetClients(n int)

	ConfigList(ctx context.Context) ([]config.Entry, error)
	ConfigSet(ctx context.Context, key, value string) error
	ConfigReset(ctx context.Context, key string) error
}

type HelloParams struct {
	Client  string `json:"client"`
	Version string `json:"version"`
	// Role is RoleCapture for a connection from the browser host, which may
	// then call only hello and capture.*. Absent for a normal client.
	Role string `json:"role,omitempty"`
}

// RoleCapture is the hello role of the native messaging host.
const RoleCapture = "capture"

type HelloResult struct {
	DaemonVersion string `json:"daemon_version"`
	Protocol      int    `json:"protocol"`
	EngineState   string `json:"engine_state"`
}

type Status struct {
	PID             int    `json:"pid"`
	Mode            string `json:"mode"`
	Uptime          int64  `json:"uptime"` // seconds
	EngineState     string `json:"engine_state"`
	Aria2Version    string `json:"aria2_version"`
	DownloadDir     string `json:"download_dir"`
	InhibitingSleep bool   `json:"inhibiting_sleep"`
	// Update is what the daemon knows about newer releases; a daemon
	// that predates it sends none.
	Update Update `json:"update,omitzero"`
}

// Update is the daemon's view of releases, in daemon.status and in the
// data of the update.available and update.installed events.
type Update struct {
	Latest    string `json:"latest,omitempty"`
	Available bool   `json:"available,omitempty"` // Latest is newer than the daemon
	Installed string `json:"installed,omitempty"` // the version lazyaria last installed itself
	NotesURL  string `json:"notes_url,omitempty"`
	Command   string `json:"command,omitempty"` // how to update, when lazyaria does not do it itself
}

type SnapshotParams struct {
	IncludeHistory bool     `json:"include_history"`
	Limit          int      `json:"limit"`
	IDs            []string `json:"ids,omitempty"` // when set, only these jobs
	// Prefixes, when set, keeps only jobs whose id starts with one of
	// them (ids are upper case). A daemon that predates it sends every job.
	Prefixes []string `json:"prefixes,omitempty"`
	// Nums, when set, keeps only jobs with these numbers. With Prefixes
	// too, a job must match both.
	Nums []int64 `json:"nums,omitempty"`
}

type SnapshotResult = daemon.Snapshot

// SubscribeParams is for jobs.subscribe, which returns {}. To see every
// change exactly once a client subscribes first, then takes jobs.snapshot,
// then drops pushed events whose seq is <= the snapshot's seq.
type SubscribeParams struct {
	Progress bool `json:"progress"`
}

type IDsParams struct {
	IDs []string `json:"ids"`
}

type RemoveParams struct {
	IDs         []string `json:"ids"`
	DeleteFiles bool     `json:"delete_files"`
}

type RemoveResult struct {
	UndoToken string   `json:"undo_token"`
	Kept      []string `json:"kept,omitempty"` // torrent folders kept: their files could not be told apart
}

type UndoParams struct {
	UndoToken string `json:"undo_token"`
}

type RefreshParams struct {
	ID  string `json:"id"`
	URI string `json:"uri"`
}

type LimitParams struct {
	ID   string `json:"id,omitempty"` // empty = global
	Down int64  `json:"down"`
	Up   int64  `json:"up"`
}

// SeedParams sets when torrents stop seeding; a nil field is left as it is.
type SeedParams struct {
	IDs     []string `json:"ids"`
	Ratio   *float64 `json:"ratio,omitempty"`
	Minutes *int     `json:"minutes,omitempty"`
}

// FirstLastParams turns first and last pieces first on or off for torrents.
type FirstLastParams struct {
	IDs []string `json:"ids"`
	On  bool     `json:"on"`
}

// MoveParams moves waiting downloads within the queue ("jobs.move").
type MoveParams struct {
	IDs []string `json:"ids"`
	To  string   `json:"to"` // top, up, down or bottom
}

type DetailsParams struct {
	ID    string `json:"id"`
	Cells int    `json:"cells"` // piece map width; clamped to 1..512
}

type SearchParams struct {
	Query  string `json:"query"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type JobResult struct {
	Job *store.Job `json:"job"`
}

type JobsResult struct {
	Jobs []*store.Job `json:"jobs"`
}

type KeyParams struct {
	Key   string `json:"key"`
	Value string `json:"value,omitempty"`
}

// ConfigEntry is a config.Entry with its source spelled out.
type ConfigEntry struct {
	Key    string   `json:"key"`
	Value  any      `json:"value"`
	Source string   `json:"source"` // default|file|env|override|flag
	Live   bool     `json:"live"`
	Help   string   `json:"help"`
	Enum   []string `json:"enum,omitempty"`
}

type ConfigListResult struct {
	Entries []ConfigEntry `json:"entries"`
}

// Text is the value as `config set` takes it: lists comma separated, an
// empty string empty. Values decoded off the wire are strings, bools,
// float64s and lists of those.
func (e ConfigEntry) Text() string {
	switch v := e.Value.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []string:
		return strings.Join(v, ",")
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = ConfigEntry{Value: x}.Text()
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(e.Value)
}

func wireEntry(e config.Entry) ConfigEntry {
	return ConfigEntry{Key: e.Key, Value: e.Value, Source: e.Source.String(), Live: e.Live, Help: e.Help, Enum: e.Enum}
}
