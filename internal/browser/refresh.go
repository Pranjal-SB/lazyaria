package browser

import (
	"context"
	"encoding/json"
	"os"
)

// Refresh brings the per-user files in line with the running lazyaria after
// an update: the extension file and its version in every External
// Extensions file of ours, and the wrapper's binary path. It only looks for
// the new extension locally (next to the binary, packaged, or cached), never
// on the network. It does nothing when nothing was installed, and on an error
// it has changed nothing.
func Refresh(e Env, exe, version string) (changed bool, err error) {
	if version == "dev" {
		return false, nil
	}
	exe = stableExe(e, exe)
	type ext struct {
		path string
		m    map[string]any
	}
	var stale []ext
	for _, b := range Known {
		if b.Kind != Chromium {
			continue
		}
		p := e.externalPath(b)
		raw, err := os.ReadFile(p)
		if p == "" || err != nil || !e.ours(p) {
			continue
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		if m["external_version"] != version {
			stale = append(stale, ext{p, m})
		}
	}
	oldExe := wrapperExe(WrapperPath(e))
	moveWrapper := oldExe != "" && oldExe != exe && fileExists(exe)

	if len(stale) > 0 {
		src, err := FindCRX(context.Background(), e, InstallOptions{Exe: exe, Version: version})
		if err != nil {
			return false, err
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return false, err
		}
		if err := writeAtomic(CRXPath(e), data, 0o644); err != nil {
			return false, err
		}
		for _, x := range stale {
			x.m["external_version"] = version
			if err := writeJSON(x.path, x.m); err != nil {
				return true, err
			}
		}
		changed = true
	}
	if moveWrapper {
		if err := writeAtomic(WrapperPath(e), []byte(wrapperScript(exe)), 0o755); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// WrapperElsewhere reports whether a host file of ours names a wrapper other
// than this environment's, as when the daemon runs with another
// XDG_DATA_HOME than the one `browser install` ran with. Refresh then has
// nothing to look at.
func WrapperElsewhere(e Env) bool {
	for _, b := range Known {
		p := e.HostManifestPath(b)
		raw, err := os.ReadFile(p)
		if p == "" || err != nil || !e.ours(p) {
			continue
		}
		var m struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(raw, &m) == nil && m.Path != "" && m.Path != WrapperPath(e) {
			return true
		}
	}
	return false
}
