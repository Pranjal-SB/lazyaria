package update

import (
	"encoding/json"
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
	From    string `json:"from"` // the version it replaced
	Starts  int    `json:"starts"`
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
// starts are watched.
func Installed(statePath, receipt, from, version string) error {
	s := LoadState(statePath)
	s.Installed, s.Pending = version, &Pending{Version: version, From: from}
	if err := s.Save(statePath); err != nil {
		return err
	}
	return setReceiptVersion(receipt, version)
}

// maxStarts is how many starts a new version gets before it counts as
// crash-looping.
const maxStarts = 2

// Started counts a daemon start of version. It reports true when version
// is the one installed last and has already started maxStarts times
// without settling, so the caller should roll back.
func Started(statePath, version string) bool {
	s := LoadState(statePath)
	if s.Pending == nil || s.Pending.Version != version {
		return false
	}
	s.Pending.Starts++
	s.Save(statePath)
	return s.Pending.Starts > maxStarts
}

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
// that was rolled back.
func Rollback(statePath, receipt, exe string) (string, error) {
	s := LoadState(statePath)
	if s.Pending == nil {
		return "", nil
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
