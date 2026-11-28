package update

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// State is what the updater remembers between runs, in update.json in the
// state dir. shortcut: the daemon and `lazyaria update` write it without a
// lock; the last writer wins, which only matters if both update at once.
type State struct {
	Latest    string    `json:"latest,omitempty"` // the latest release at the last check
	CheckedAt time.Time `json:"checked_at,omitzero"`
	Installed string    `json:"installed,omitempty"` // the last version installed by lazyaria itself
	Bad       []string  `json:"bad,omitempty"`       // versions rolled back; never installed again
	Pending   *Pending  `json:"pending,omitempty"`   // an install not yet seen to start well
}

// Pending is a freshly installed version until a daemon of it has started
// and run for a while.
type Pending struct {
	Version string `json:"version"`
	From    string `json:"from"`   // the version it replaced
	Schema  int    `json:"schema"` // the database schema version before it ran; -1 unknown
	Starts  int    `json:"starts"` // daemon starts that took the lock
}

// StatePath is the state file in the state dir.
func StatePath(stateDir string) string { return filepath.Join(stateDir, "update.json") }

// LoadState reads the state; a missing or broken file is an empty state.
func LoadState(path string) State {
	var s State
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func (s State) Save(path string) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	return writeAtomic(path, append(b, '\n'), 0o600)
}

// IsBad reports whether version was rolled back before.
func (s State) IsBad(version string) bool { return slices.Contains(s.Bad, version) }

// Installed records a version Install just put in place, so its first
// starts are watched. schema is the database schema version before the
// new version ran, or -1 when unknown.
func Installed(statePath, receipt, from, version string, schema int) error {
	s := LoadState(statePath)
	s.Installed, s.Pending = version, &Pending{Version: version, From: from, Schema: schema}
	if err := s.Save(statePath); err != nil {
		return err
	}
	return setReceiptVersion(receipt, version)
}

// maxStarts is how many starts a new version gets before it counts as
// crash-looping.
const maxStarts = 2

// Started counts a start of version. Call it only once the daemon holds
// the lock, so a daemon that loses the race to another one is not counted.
func Started(statePath, version string) {
	s := LoadState(statePath)
	if s.Pending != nil && s.Pending.Version == version {
		s.Pending.Starts++
		s.Save(statePath)
	}
}

// CrashLooping reports whether version is the one installed last and has
// started maxStarts times without settling, so the caller should roll back.
func CrashLooping(statePath, version string) bool {
	s := LoadState(statePath)
	return s.Pending != nil && s.Pending.Version == version && s.Pending.Starts >= maxStarts
}

// ErrSchemaMoved means a rollback was skipped: the new version upgraded
// the database, which the old version can no longer open.
var ErrSchemaMoved = errors.New("the new version upgraded the database, which the old version cannot open, so it stays installed")

// Settle marks version as good: a daemon of it has run long enough or
// stopped cleanly.
func Settle(statePath, version string) {
	s := LoadState(statePath)
	if s.Pending != nil && s.Pending.Version == version {
		s.Pending = nil
		s.Save(statePath)
	}
}

// IsPending reports whether version was installed and has not settled yet.
func IsPending(statePath, version string) bool {
	s := LoadState(statePath)
	return s.Pending != nil && s.Pending.Version == version
}

// Rollback puts the previous binary back at exe and records the pending
// version as bad, so it is never installed again. It returns the version
// that was rolled back. schemaNow is the database schema version now, or
// -1 when unknown: when the new version raised it, the old binary could
// not open the database, so Rollback stops watching the new version and
// returns ErrSchemaMoved instead.
func Rollback(statePath, receipt, exe string, schemaNow int) (string, error) {
	s := LoadState(statePath)
	if s.Pending == nil {
		return "", nil
	}
	if s.Pending.Schema >= 0 && schemaNow > s.Pending.Schema {
		v := s.Pending.Version
		s.Pending = nil
		s.Save(statePath)
		return v, ErrSchemaMoved
	}
	exe, err := filepath.EvalSymlinks(exe) // replace the binary, not a link to it
	if err != nil {
		return "", err
	}
	if err := os.Rename(OldPath(exe), exe); err != nil {
		return "", err
	}
	bad, from := s.Pending.Version, s.Pending.From
	s.Bad = append(s.Bad, bad)
	s.Pending = nil
	if s.Installed == bad {
		s.Installed = ""
	}
	if err := s.Save(statePath); err != nil {
		return bad, err
	}
	return bad, setReceiptVersion(receipt, from)
}

// FirstRunOf records that version has run, in the file at path. It returns
// the version that ran before when it differs, so the caller can say what
// changed; "" on the very first run or when nothing changed.
func FirstRunOf(path, version string) string {
	b, _ := os.ReadFile(path)
	prev := string(b)
	if prev == version {
		return ""
	}
	writeAtomic(path, []byte(version), 0o600)
	return prev
}
