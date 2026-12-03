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
	if m == nil { // the file held "null"
		m = map[string]string{}
	}
	return m
}

// queryDefault returns the desktop ID that opens typ ("" if none); the error
// means the answer is unknown.
func queryDefault(e browser.Env, typ string) (string, error) {
	p, err := e.LookPath("xdg-mime")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, "query", "default", typ).Output()
	return strings.TrimSpace(string(out)), err
}

// pendingKey lists the types whose previous handler still has to go back,
// after a release that failed part-way.
const pendingKey = "pending"

// claim records the current handlers and makes lazyaria the default.
func claim(e browser.Env) error {
	if _, err := e.LookPath("xdg-mime"); err != nil {
		return ErrNoXdgMime
	}
	rec := readRecord(e)
	pending := strings.Fields(rec[pendingKey])
	delete(rec, pendingKey)
	for _, t := range linkTypes {
		if contains(pending, t) {
			continue // a failed restore left our line out; the saved handler still has to go back
		}
		// Keep the saved handler while the default is still ours or unknown;
		// otherwise the user chose something since, and that gets the link back.
		if cur, err := queryDefault(e, t); err == nil && cur != browser.DesktopLinksID {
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
// A failed restore keeps the record, so a second release retries it.
func release(e browser.Env) error {
	_, err := e.LookPath("xdg-mime")
	haveMime := err == nil
	rec := readRecord(e)
	pending := strings.Fields(rec[pendingKey])
	var ours, restore []string // ours: lines to drop; restore: types whose default is known to be ours
	for _, t := range linkTypes {
		cur, err := queryDefault(e, t)
		if !haveMime || err != nil || cur == browser.DesktopLinksID {
			ours = append(ours, t)
		}
		if haveMime && err == nil && cur == browser.DesktopLinksID {
			restore = append(restore, t)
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
	var failed []string
	var rerr error
	if haveMime {
		for _, t := range linkTypes {
			if !contains(restore, t) && !contains(pending, t) {
				continue
			}
			prev := rec[t]
			if cur, err := queryDefault(e, t); prev == "" || !desktopExists(e, prev) || (err == nil && cur == prev) {
				continue
			}
			if err := run(e, "xdg-mime", "default", prev, t); err != nil {
				failed = append(failed, t)
				rerr = err
			}
		}
	}
	if len(failed) > 0 {
		rec[pendingKey] = strings.Join(failed, " ")
		b, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		if err := writeAtomic(recordPath(e), b); err != nil {
			return err
		}
		return rerr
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
		fields := strings.Split(v, ";")
		if !contains(fields, id) {
			out = append(out, l) // not ours: untouched
			continue
		}
		var keep []string
		for _, f := range fields {
			if f != "" && f != id {
				keep = append(keep, f)
			}
		}
		if len(keep) > 0 {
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
