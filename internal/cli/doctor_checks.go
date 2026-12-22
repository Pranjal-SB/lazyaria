package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"

	"github.com/Pranjal-SB/lazyaria/internal/aria2"
	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/fsinfo"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
	"github.com/Pranjal-SB/lazyaria/internal/xattr"
	"github.com/Pranjal-SB/lazyaria/internal/ytdlp"
)

func checkAria2(s *config.Settings) checkDoc {
	if s.Engine.AttachURL != "" {
		return checkDoc{Check: "aria2c", OK: true, Detail: "attached to " + s.Engine.AttachURL + "; no local aria2c needed"}
	}
	v, err := aria2.CheckVersion(s.Engine.Aria2cPath)
	if err != nil {
		return checkDoc{Check: "aria2c", Detail: err.Error(),
			Fix: "install or upgrade aria2 (≥ 1.35): `" + aria2.InstallHintFrom(osReleasePath) + "`, or set engine.aria2c_path"}
	}
	path, _ := exec.LookPath(s.Engine.Aria2cPath)
	return checkDoc{Check: "aria2c", OK: true, Detail: "aria2 " + v + " at " + path}
}

// ownedPath is nil when path is ours, of the right kind, with mode perm.
func ownedPath(path string, perm os.FileMode, socket bool) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	switch {
	case !ok || int(st.Uid) != os.Getuid():
		return fmt.Errorf("%s is not owned by you", path)
	case socket && fi.Mode().Type() != os.ModeSocket:
		return fmt.Errorf("%s is not a socket", path)
	case !socket && !fi.IsDir():
		return fmt.Errorf("%s is not a directory", path)
	case fi.Mode().Perm() != perm:
		return fmt.Errorf("%s has mode %o, want %o", path, fi.Mode().Perm(), perm)
	}
	return nil
}

func checkRuntimeDir(p config.Paths) checkDoc {
	row := checkDoc{Check: "runtime dir", OK: true, Detail: p.RuntimeDir}
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		row.Detail += " (XDG_RUNTIME_DIR is not set, using a fallback)"
		row.Fix = "log in through systemd-logind or elogind, which set XDG_RUNTIME_DIR"
	}
	if err := ownedPath(p.RuntimeDir, 0o700, false); err != nil && !errors.Is(err, os.ErrNotExist) {
		row.OK, row.Detail, row.Fix = false, err.Error(), "remove "+p.RuntimeDir+"; the daemon recreates it with mode 0700"
	}
	return row
}

func checkSocket(p config.Paths) checkDoc {
	err := ownedPath(p.Socket, 0o600, true)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return checkDoc{Check: "socket", OK: true, Detail: "no socket at " + p.Socket + " (daemon not running)"}
	case err != nil:
		return checkDoc{Check: "socket", Detail: err.Error(), Fix: "stop the daemon and remove " + p.Socket + "; it is recreated with mode 0600"}
	}
	return checkDoc{Check: "socket", OK: true, Detail: p.Socket + ", mode 0600, yours"}
}

func checkDB(p config.Paths) checkDoc {
	v, err := store.SchemaVersion(p.DB)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return checkDoc{Check: "database", OK: true, Detail: "not created yet; the daemon creates " + p.DB}
	case err != nil:
		return checkDoc{Check: "database", Detail: fmt.Sprintf("%s: %v", p.DB, err),
			Fix: "check the permissions of " + p.StateDir + "; moving the file away starts fresh but loses the job history"}
	}
	return checkDoc{Check: "database", OK: true, Detail: fmt.Sprintf("%s, schema v%d", p.DB, v)}
}

func checkDownloadDir(dir string) checkDoc {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return checkDoc{Check: "download dir", OK: true, Idle: true, Detail: dir + " does not exist yet; it is created on the first download"}
	}
	f, err := os.CreateTemp(dir, ".lazyaria-doctor-*")
	if err != nil {
		reason := err
		if pe, ok := errors.AsType[*fs.PathError](err); ok {
			reason = pe.Err
		}
		return checkDoc{Check: "download dir", Detail: dir + " is not writable: " + reason.Error(), Fix: "make it writable, or set downloads.dir"}
	}
	f.Close()
	os.Remove(f.Name())
	free, _ := fsinfo.FreeBytes(dir)
	return checkDoc{Check: "download dir", OK: true,
		Detail: fmt.Sprintf("%s, writable, %s free, %s", dir, textutil.Bytes(int64(free), false), fsinfo.TypeName(dir))}
}

func checkXattr(dir string, s *config.Settings) checkDoc {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return checkDoc{Check: "xattr", OK: true, Idle: true, Detail: "not checked, the download folder does not exist yet"}
	}
	if xattr.Supported(dir) {
		return checkDoc{Check: "xattr", OK: true, Detail: "supported; finished files get their origin URL"}
	}
	return checkDoc{Check: "xattr", OK: !s.Privacy.StampOriginXattr, Detail: "user xattrs are not supported in " + dir,
		Fix: "origin URLs cannot be stamped here; set privacy.stamp_origin_xattr = false to silence this"}
}

// checkLogind looks for the directory logind (and elogind) maintain.
// shortcut: no D-Bus round trip, so a logind that is installed but
// refusing inhibitors still shows as present.
func checkLogind(s *config.Settings) checkDoc {
	if runtime.GOOS != "linux" {
		return checkDoc{Check: "logind", OK: true, Detail: "not used on " + runtime.GOOS}
	}
	if _, err := os.Stat("/run/systemd/seats"); err == nil {
		return checkDoc{Check: "logind", OK: true, Detail: "present; downloads keep the machine awake"}
	}
	return checkDoc{Check: "logind", OK: !s.Reliability.InhibitSleep, Detail: "not found; the machine may sleep mid-download",
		Fix: "run systemd-logind or elogind, or set reliability.inhibit_sleep = false to silence this"}
}

// checkKeys reports [keys] bindings that clash or name a key that cannot
// be bound. A running daemon's bindings are used, since they include the
// ones saved with config set.
func checkKeys(d daemonView, s *config.Settings) checkDoc {
	c := *s
	c.Keys = maps.Clone(s.Keys)
	for k, v := range d.settings {
		if strings.HasPrefix(k, "keys.") {
			config.Set(&c, k, ipc.ConfigEntry{Value: v}.Text()) // one this build does not know stays out
		}
	}
	if p := tui.KeymapProblems(&c); len(p) > 0 {
		return checkDoc{Check: "keys", Detail: strings.Join(p, "; "),
			Fix: "change the [keys] table with `lazyaria config edit`, or drop a saved binding with `lazyaria config reset keys.<action>`"}
	}
	return checkDoc{Check: "keys", OK: true, Detail: "no key is bound twice"}
}

func checkTerminal() checkDoc {
	term := os.Getenv("TERM")
	colour := "16 colours"
	switch ct := os.Getenv("COLORTERM"); {
	case os.Getenv("NO_COLOR") != "":
		colour = "no colour (NO_COLOR)"
	case ct == "truecolor" || ct == "24bit":
		colour = "truecolor"
	case strings.Contains(term, "256"):
		colour = "256 colours"
	}
	row := checkDoc{Check: "terminal", OK: term != "" && term != "dumb", Detail: fmt.Sprintf("TERM=%s, %s", term, colour)}
	switch {
	case !row.OK:
		row.Fix = "the TUI needs a real terminal; set TERM (e.g. xterm-256color)"
	case os.Getenv("TMUX") != "":
		row.Fix = "in tmux, `set -g mouse on` and `set -g allow-passthrough on` for mouse, OSC 8 links and OSC 52 copy"
	}
	return row
}

var proxyVars = []string{"http_proxy", "https_proxy", "ftp_proxy", "all_proxy", "no_proxy",
	"HTTP_PROXY", "HTTPS_PROXY", "FTP_PROXY", "ALL_PROXY", "NO_PROXY"}

// checkProxy lists the proxy variables the daemon runs with, a common
// cause of downloads that cannot connect: its
// own environment where /proc shows it, else ours, which a daemon started
// on demand inherits.
func checkProxy(d daemonView, s *config.Settings) checkDoc {
	env, from := os.Environ(), "this shell"
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", d.pid)); d.pid > 0 && err == nil {
		env, from = strings.Split(string(bytes.TrimRight(b, "\x00")), "\x00"), "daemon"
	}
	var seen []string
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		for _, name := range proxyVars {
			if k == name && v != "" {
				seen = append(seen, k+"="+textutil.MaskProxy(v))
			}
		}
	}
	proxy := s.Network.AllProxy
	if v, ok := d.settings["network.all_proxy"].(string); ok {
		proxy = v
	}
	if proxy != "" {
		seen = append(seen, "network.all_proxy="+textutil.MaskProxy(proxy))
	}
	if len(seen) == 0 {
		return checkDoc{Check: "proxy", OK: true, Detail: "none (" + from + ")"}
	}
	return checkDoc{Check: "proxy", OK: true, Detail: strings.Join(seen, ", ") + " (" + from + ")"}
}

func optionalTools() []checkDoc {
	var rows []checkDoc
	for _, tool := range []string{"ffmpeg", "notify-send", "wl-paste"} {
		use := "for future modules"
		if tool == "notify-send" {
			use = "for magnet and .torrent notifications"
		}
		row := checkDoc{Check: tool, OK: true, Detail: "not found (optional, " + use + ")"}
		if p, err := exec.LookPath(tool); err == nil {
			row.Detail = "found at " + p + " (optional, " + use + ")"
		}
		rows = append(rows, row)
	}
	return rows
}

// checkVideo reports yt-dlp, the JavaScript runtime and yt-dlp-ejs. All three
// are optional, so none fails the doctor; a fix line marks what to improve.
func checkVideo(ctx context.Context, s *config.Settings) []checkDoc {
	r := ytdlp.Detect(ctx, *s)
	tool := checkDoc{Check: "yt-dlp", OK: true}
	switch {
	case !r.Found():
		tool.Detail = "not found (optional, for video pages)"
		tool.Fix = "install yt-dlp with your package manager or `pipx install yt-dlp`, or set video.ytdlp_path"
	case r.Date.IsZero():
		tool.Detail = fmt.Sprintf("%s at %s", r.Version, r.Path)
	default:
		tool.Detail = fmt.Sprintf("%s at %s, %d days old", r.Version, r.Path, r.AgeDays)
		if r.Stale() {
			tool.Fix = fmt.Sprintf("older than %d days; sites change often, update it with `yt-dlp -U` or your package manager", ytdlp.StaleDays)
		}
	}

	rt := checkDoc{Check: "js runtime", OK: true}
	switch {
	case s.Video.JSRuntime == "none":
		rt.Detail = "disabled by video.js_runtime (optional, YouTube needs one)"
	case r.Runtime.OK:
		rt.Detail = fmt.Sprintf("%s %s at %s", r.Runtime.Name, r.Runtime.Version, r.Runtime.Path)
	case r.Runtime.Path != "":
		rt.Detail = fmt.Sprintf("%s %s at %s is too old (optional, YouTube needs one)", r.Runtime.Name, r.Runtime.Version, r.Runtime.Path)
		rt.Fix = "update it: yt-dlp needs Deno 2.3+, Node 22+ or QuickJS 2025-04-26+"
	default:
		rt.Detail = "not found (optional, YouTube needs one)"
		rt.Fix = "install Deno 2.3+ or Node 22+, or set video.js_runtime"
	}

	ejs := checkDoc{Check: "yt-dlp-ejs", OK: true}
	switch {
	case !r.Found():
		ejs.Detail = "not checked, yt-dlp not found"
	case r.EJS:
		ejs.Detail = "installed"
	default:
		ejs.Detail = "not installed (optional, YouTube needs it)"
		ejs.Fix = "install the yt-dlp-ejs package, or use the yt-dlp release that bundles it"
	}
	return []checkDoc{tool, rt, ejs}
}
