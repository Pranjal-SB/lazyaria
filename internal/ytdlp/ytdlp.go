// Package ytdlp finds yt-dlp and a JavaScript runtime it can use, and turns
// the video settings into yt-dlp arguments. It never downloads anything.
package ytdlp

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/config"
)

// StaleDays is the age after which an installed yt-dlp counts as old:
// sites change often and an old build stops working on them.
const StaleDays = 60

const probeTimeout = 5 * time.Second

// Runtime is a JavaScript runtime yt-dlp can use for sites that need one.
// OK is true only when it was found and is new enough.
type Runtime struct {
	Name    string // deno, node or quickjs
	Path    string
	Version string
	OK      bool
}

// Report is what Detect found. Path is empty when yt-dlp is missing.
type Report struct {
	Path    string
	Version string
	Date    time.Time // build date taken from the version; zero when unreadable
	AgeDays int       // days since Date; 0 when Date is zero
	Runtime Runtime
	EJS     bool // the yt-dlp-ejs component is installed
}

// Found reports whether yt-dlp itself was found.
func (r Report) Found() bool { return r.Path != "" }

// Stale reports whether yt-dlp is older than StaleDays.
func (r Report) Stale() bool { return r.AgeDays > StaleDays }

// now is replaced by tests.
var now = time.Now

// Detect looks for yt-dlp and a runtime according to the video settings.
// A missing tool is not an error: the report just has empty fields. The
// runtime is probed even when yt-dlp is missing.
func Detect(ctx context.Context, s config.Settings) Report {
	var r Report
	bin := s.Video.YtdlpPath
	if bin == "" {
		bin = "yt-dlp"
	}
	r.Runtime = detectRuntime(ctx, s.Video.JSRuntime)
	path, ok := lookPath(bin)
	if !ok {
		return r
	}
	r.Path = path
	if out, ok := probe(ctx, path, "--version"); ok {
		r.Version = firstLine(out)
		if d, ok := parseDate(r.Version); ok {
			r.Date = d
			r.AgeDays = max(0, int(now().Sub(d).Hours()/24))
		}
	}
	r.EJS = hasEJS(ctx, path)
	return r
}

// RuntimeArg is the value for yt-dlp's --js-runtimes option, "name:/abs/path",
// or "" when no usable runtime was found.
func RuntimeArg(r Report) string {
	if !r.Runtime.OK {
		return ""
	}
	return r.Runtime.Name + ":" + r.Runtime.Path
}

// Selector turns video.default into the yt-dlp format arguments, such as
// "-S res:1080".
func Selector(def string) (string, error) { return config.VideoSelector(def) }

// runtimes lists the candidates in the order auto tries them.
var runtimes = []struct{ name, exe string }{
	{"deno", "deno"},
	{"node", "node"},
	{"quickjs", "qjs"},
}

func detectRuntime(ctx context.Context, want string) Runtime {
	if want == "none" {
		return Runtime{}
	}
	for _, c := range runtimes {
		if want != "auto" && want != c.name {
			continue
		}
		path, ok := lookPath(c.exe)
		if !ok {
			continue
		}
		rt := Runtime{Name: c.name, Path: path}
		rt.Version, rt.OK = runtimeVersion(ctx, c.name, path)
		if rt.OK || want != "auto" {
			return rt
		}
	}
	return Runtime{}
}

var (
	denoVersion  = regexp.MustCompile(`^deno (\d+)\.(\d+)`)
	nodeVersion  = regexp.MustCompile(`^v(\d+)\.\d+`)
	quickVersion = regexp.MustCompile(`QuickJS version (\d{4}-\d{2}-\d{2})`)
	ejsBanner    = regexp.MustCompile(`yt_dlp_ejs-\d`)
)

// quickjsMin is the oldest QuickJS build yt-dlp accepts.
var quickjsMin = time.Date(2025, 4, 26, 0, 0, 0, 0, time.UTC)

// runtimeVersion returns the version text and whether it is new enough.
func runtimeVersion(ctx context.Context, name, path string) (string, bool) {
	switch name {
	case "deno":
		out, _ := probe(ctx, path, "--version")
		m := denoVersion.FindStringSubmatch(out)
		if m == nil {
			return "", false
		}
		major, _ := strconv.Atoi(m[1])
		minor, _ := strconv.Atoi(m[2])
		v := strings.TrimPrefix(firstLine(out), "deno ")
		v, _, _ = strings.Cut(v, " ")
		return v, major > 2 || (major == 2 && minor >= 3)
	case "node":
		out, _ := probe(ctx, path, "--version")
		m := nodeVersion.FindStringSubmatch(firstLine(out))
		if m == nil {
			return "", false
		}
		major, _ := strconv.Atoi(m[1])
		return strings.TrimPrefix(firstLine(out), "v"), major >= 22
	}
	// qjs prints its banner with --help and may exit non-zero.
	out, _ := probe(ctx, path, "--help")
	m := quickVersion.FindStringSubmatch(out)
	if m == nil {
		return "", false
	}
	d, err := time.Parse(time.DateOnly, m[1])
	return m[1], err == nil && !d.Before(quickjsMin)
}

// hasEJS reads the verbose banner, which lists the optional libraries yt-dlp
// found, including yt_dlp_ejs. It needs no network. yt-dlp exits non-zero
// without a URL, so only the output counts.
func hasEJS(ctx context.Context, path string) bool {
	out, _ := probe(ctx, path, "-v", "--ignore-config")
	return ejsBanner.MatchString(out)
}

// probe runs a short command and returns its combined output. ok is false
// when the command could not run at all; a non-zero exit still returns the
// output with ok true.
func probe(ctx context.Context, path string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	var buf bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	if _, exit := err.(*exec.ExitError); err != nil && !exit {
		return "", false
	}
	return buf.String(), true
}

func lookPath(name string) (string, bool) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", false
	}
	return abs, true
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// parseDate reads the leading YYYY.MM.DD of a yt-dlp version; nightly
// builds append a time part.
func parseDate(v string) (time.Time, bool) {
	parts := strings.SplitN(v, ".", 4)
	if len(parts) < 3 {
		return time.Time{}, false
	}
	d, err := time.Parse("2006.1.2", strings.Join(parts[:3], "."))
	return d, err == nil
}
