package desktop

import (
	"os"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// Refresh points the entries of ours at the running binary after an update.
// It never creates a file, skips dev builds, and keeps an entry whose new
// binary is not a regular file.
func Refresh(e browser.Env, exe, version string) (changed bool, err error) {
	if version == "dev" {
		return false, nil
	}
	exe = browser.StableExe(e, exe)
	if st, err := os.Stat(exe); err != nil || !st.Mode().IsRegular() {
		return false, nil
	}
	for _, p := range []Part{App, Links} {
		b, err := os.ReadFile(p.file(e))
		if err != nil {
			continue
		}
		if old := entryExe(string(b)); old == "" || old == exe {
			continue
		}
		c, err := p.entry(exe)
		if err != nil {
			return changed, err
		}
		if err := writeAtomic(p.file(e), []byte(c)); err != nil {
			return changed, err
		}
		changed = true
	}
	if changed {
		updateDatabase(e)
	}
	return changed, nil
}
