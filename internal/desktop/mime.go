package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// ErrNoXdgMime means the links entry is written but lazyaria could not
// become the default handler.
var ErrNoXdgMime = errors.New("xdg-mime not found, so lazyaria could not become the default for magnet links and .torrent files; install xdg-utils, then run `laria desktop install links`")

var linkTypes = []string{"x-scheme-handler/magnet", "application/x-bittorrent"}

func stateHome(e browser.Env) string {
	if d := e.Getenv("XDG_STATE_HOME"); d != "" {
		return d
	}
	return filepath.Join(e.Getenv("HOME"), ".local", "state")
}

// recordPath holds the handlers that were the default before lazyaria.
func recordPath(e browser.Env) string {
	return filepath.Join(stateHome(e), "lazyaria", "desktop-links.json")
}

func readRecord(e browser.Env) map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(recordPath(e)); err == nil {
		_ = json.Unmarshal(b, &m) // a bad record means no previous handler
	}
	return m
}

// queryDefault returns the desktop ID that opens typ ("" if none).
func queryDefault(e browser.Env, typ string) string {
	p, err := e.LookPath("xdg-mime")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, "query", "default", typ).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// claim records the current handlers and makes lazyaria the default.
func claim(e browser.Env) error {
	if _, err := e.LookPath("xdg-mime"); err != nil {
		return ErrNoXdgMime
	}
	rec := readRecord(e)
	for _, t := range linkTypes {
		// Keep the saved handler only while the default is still ours;
		// otherwise the user chose something since, and that gets the link back.
		if cur := queryDefault(e, t); cur != browser.DesktopLinksID {
			rec[t] = cur
		}
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := writeAtomic(recordPath(e), b); err != nil {
		return err
	}
	return run(e, "xdg-mime", append([]string{"default", browser.DesktopLinksID}, linkTypes...)...)
}

// release gives the links back: our lines leave mimeapps.list and the
// recorded handler (if still installed and not already the default) returns.
func release(e browser.Env) error {
	_, err := e.LookPath("xdg-mime")
	haveMime := err == nil
	var ours []string
	for _, t := range linkTypes {
		if !haveMime || queryDefault(e, t) == browser.DesktopLinksID {
			ours = append(ours, t)
		}
	}
	list := filepath.Join(configHome(e), "mimeapps.list")
	if b, err := os.ReadFile(list); err == nil {
		if out := dropID(string(b), browser.DesktopLinksID, ours); out != string(b) {
			if err := writeAtomic(list, []byte(out)); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if haveMime {
		rec := readRecord(e)
		for _, t := range ours {
			if prev := rec[t]; prev != "" && desktopExists(e, prev) && queryDefault(e, t) != prev {
				if err := run(e, "xdg-mime", "default", prev, t); err != nil {
					return err
				}
			}
		}
	}
	if err := os.Remove(recordPath(e)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func configHome(e browser.Env) string {
	if d := e.Getenv("XDG_CONFIG_HOME"); d != "" {
		return d
	}
	return filepath.Join(e.Getenv("HOME"), ".config")
}

// desktopExists looks for an entry in the data dirs.
// shortcut: no mapping of "-" in a desktop ID to a subdirectory.
func desktopExists(e browser.Env, id string) bool {
	dirs := e.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	for _, d := range append([]string{dataHome(e)}, filepath.SplitList(dirs)...) {
		if exists(filepath.Join(d, "applications", id)) {
			return true
		}
	}
	return false
}

// dropID removes id from the values of the given types in the
// [Default Applications] section and changes nothing else.
func dropID(content, id string, types []string) string {
	lines := strings.Split(content, "\n")
	out := lines[:0:0]
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "[") {
			in = strings.TrimSpace(l) == "[Default Applications]"
		}
		k, v, ok := strings.Cut(l, "=")
		if !in || !ok || !contains(types, strings.TrimSpace(k)) {
			out = append(out, l)
			continue
		}
		var keep []string
		for _, f := range strings.Split(v, ";") {
			if f != "" && f != id {
				keep = append(keep, f)
			}
		}
		if len(keep) == len(strings.Split(strings.TrimSuffix(v, ";"), ";")) {
			out = append(out, l) // not ours: untouched
		} else if len(keep) > 0 {
			out = append(out, k+"="+strings.Join(keep, ";")+";")
		}
	}
	return strings.Join(out, "\n")
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
