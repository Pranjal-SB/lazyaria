//go:build e2ecrash

package cli

import (
	"os"
	"time"
)

// Built only into the end-to-end tests' binary (-tags e2ecrash):
// LAZYARIA_E2E_UPDATE_TICK=<duration> replaces the minute the daemon waits
// before its first update check and between looks for idle.
func init() {
	if d, err := time.ParseDuration(os.Getenv("LAZYARIA_E2E_UPDATE_TICK")); err == nil && d > 0 {
		updateFirst, updatePoll = d, d
	}
}
