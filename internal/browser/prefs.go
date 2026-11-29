package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// chromiumFacts is what a Chromium profile says about our extension.
type chromiumFacts struct {
	present  bool // extensions.settings has our id
	disabled bool
	removed  bool // our id is in external_uninstalls
}

// readChromium merges Preferences and Secure Preferences of every profile
// under udd.
func readChromium(udd, id string) (f chromiumFacts) {
	dirs, _ := filepath.Glob(filepath.Join(udd, "*"))
	for _, d := range dirs {
		for _, name := range []string{"Preferences", "Secure Preferences"} {
			b, err := os.ReadFile(filepath.Join(d, name))
			if err != nil {
				continue
			}
			var p struct {
				Extensions struct {
					Settings map[string]struct {
						DisableReasons json.RawMessage `json:"disable_reasons"`
					} `json:"settings"`
					ExternalUninstall []string `json:"external_uninstalls"`
				} `json:"extensions"`
			}
			if json.Unmarshal(b, &p) != nil {
				continue
			}
			if slices.Contains(p.Extensions.ExternalUninstall, id) {
				f.removed = true
			}
			if s, ok := p.Extensions.Settings[id]; ok {
				f.present = true
				// An int bitmask in current Chromium, a list in older ones.
				r := strings.TrimSpace(string(s.DisableReasons))
				if r != "" && r != "null" && r != "0" && r != "[]" {
					f.disabled = true
				}
			}
		}
	}
	return f
}

// firefoxFacts is what a Firefox profile says about our add-on.
type firefoxFacts struct{ present, active bool }

// readFirefox looks for the add-on in every profile named by profiles.ini.
func readFirefox(udd string) (f firefoxFacts) {
	b, err := os.ReadFile(filepath.Join(udd, "profiles.ini"))
	if err != nil {
		return f
	}
	var path string
	var rel bool
	var profiles []string
	flush := func() {
		if path != "" {
			if rel {
				path = filepath.Join(udd, path)
			}
			profiles = append(profiles, path)
		}
		path, rel = "", false
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "["):
			flush()
		case strings.HasPrefix(line, "Path="):
			path = strings.TrimPrefix(line, "Path=")
		case line == "IsRelative=1":
			rel = true
		}
	}
	flush()
	for _, p := range profiles {
		b, err := os.ReadFile(filepath.Join(p, "extensions.json"))
		if err != nil {
			continue
		}
		var ej struct {
			Addons []struct {
				ID           string `json:"id"`
				Active       bool   `json:"active"`
				UserDisabled bool   `json:"userDisabled"`
			} `json:"addons"`
		}
		if json.Unmarshal(b, &ej) != nil {
			continue
		}
		for _, a := range ej.Addons {
			if a.ID == GeckoID {
				f.present = true
				if a.Active && !a.UserDisabled {
					f.active = true
				}
			}
		}
	}
	return f
}
