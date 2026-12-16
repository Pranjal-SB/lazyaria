package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const videoModuleMessage = "this page needs the video module, planned for a later release"

// ErrNeedsVideoModule is returned for pages that yield a playlist, separate
// video and audio files, or a stream rather than one plain file.
var ErrNeedsVideoModule = &BadRequestError{errors.New(videoModuleMessage)}

// ErrUnsupportedURL means yt-dlp has no extractor for the page, so the caller
// can fall back to an ordinary download.
var ErrUnsupportedURL = errors.New("yt-dlp does not support this page")

// resolverError is any other resolver failure; its text is safe to show.
type resolverError struct{ msg string }

func (e *resolverError) Error() string { return e.msg }

const resolveTimeout = 60 * time.Second

// pick is the one plain file a page resolves to.
type pick struct {
	URL     string
	Headers map[string]string // User-Agent, Referer, Cookie when present
	Title   string
	Ext     string
}

type resolver struct {
	bin        string
	runtimeArg string // "<name>:<abs path>", empty for none
	timeout    time.Duration
	now        func() time.Time
	run        func(ctx context.Context, args ...string) (stdout, stderr []byte, err error)
}

func newResolver(bin, runtimeArg string) resolver {
	r := resolver{bin: bin, runtimeArg: runtimeArg, now: time.Now}
	r.run = r.exec
	return r
}

func (r resolver) exec(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, r.bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// pick asks yt-dlp for the page's info and reduces it to one plain file.
// sel is a validated selector such as "-S res:1080" or "-f ba".
func (r resolver) pick(ctx context.Context, page, sel, cookieFile string) (pick, error) {
	args := []string{"-J", "--ignore-config", "--no-playlist"}
	if r.runtimeArg != "" {
		args = append(args, "--js-runtimes", r.runtimeArg)
	}
	if cookieFile != "" {
		args = append(args, "--cookies", cookieFile)
	}
	args = append(args, strings.Fields(sel)...)
	args = append(args, "--", page)

	timeout := r.timeout
	if timeout == 0 {
		timeout = resolveTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, stderr, err := r.run(ctx, args...)
	if err != nil {
		if _, ok := errors.AsType[*exec.Error](err); ok || errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return pick{}, &resolverError{"yt-dlp is not installed or not found; run lazyaria doctor"}
		}
		if ctx.Err() != nil {
			return pick{}, &resolverError{fmt.Sprintf("yt-dlp took longer than %s", timeout)}
		}
		return pick{}, errorFromStderr(stderr, cookieFile)
	}
	return pickFromJSON(out, sel)
}

// errorFromStderr shows only the last ERROR line, never the cookie path and
// never the raw output.
func errorFromStderr(stderr []byte, cookieFile string) error {
	var last string
	for line := range strings.Lines(string(stderr)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "ERROR:") {
			last = line
		}
	}
	if last == "" {
		return &resolverError{"yt-dlp failed to read this page"}
	}
	if strings.Contains(last, "Unsupported URL") {
		return ErrUnsupportedURL
	}
	if cookieFile != "" {
		last = strings.ReplaceAll(last, cookieFile, "cookies")
	}
	return &resolverError{last}
}

type infoJSON struct {
	Type             string            `json:"_type"`
	Title            string            `json:"title"`
	Ext              string            `json:"ext"`
	URL              string            `json:"url"`
	Protocol         string            `json:"protocol"`
	Cookies          string            `json:"cookies"`
	Headers          map[string]string `json:"http_headers"`
	Entries          []json.RawMessage `json:"entries"`
	RequestedFormats []struct {
		URL string `json:"url"`
	} `json:"requested_formats"`
}

// pickFromJSON turns yt-dlp's info JSON into one plain http(s) file, or an
// error when the page would need more than that. sel is unused today: the
// selector already shaped the JSON.
func pickFromJSON(data []byte, _ string) (pick, error) {
	var info infoJSON
	if err := json.Unmarshal(data, &info); err != nil {
		return pick{}, &resolverError{"yt-dlp returned an answer lazyaria could not read"}
	}
	if info.Type == "playlist" || info.Type == "multi_video" || len(info.Entries) > 0 || len(info.RequestedFormats) > 1 {
		return pick{}, ErrNeedsVideoModule
	}
	u := info.URL
	if u == "" && len(info.RequestedFormats) == 1 {
		u = info.RequestedFormats[0].URL
	}
	if u == "" {
		return pick{}, &resolverError{"yt-dlp found no downloadable file on this page"}
	}
	if info.Protocol != "http" && info.Protocol != "https" {
		return pick{}, ErrNeedsVideoModule
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return pick{}, ErrNeedsVideoModule
	}
	p := pick{URL: u, Title: info.Title, Ext: info.Ext, Headers: map[string]string{}}
	for k, v := range info.Headers {
		switch strings.ToLower(k) {
		case "user-agent":
			p.Headers["User-Agent"] = v
		case "referer":
			p.Headers["Referer"] = v
		case "cookie":
			p.Headers["Cookie"] = v
		}
	}
	if info.Cookies != "" {
		p.Headers["Cookie"] = info.Cookies
	}
	return p, nil
}

// cookieRecord is one browser cookie handed to yt-dlp.
type cookieRecord struct {
	Name, Value, Domain, Path string
	Secure, HTTPOnly          bool
	Expires                   int64 // unix seconds, 0 for a session cookie
}

const cookieDirPrefix = "laria-cookie-"

// writeCookieFile writes records in Netscape format into a fresh private
// folder under runtimeDir. cleanup removes the folder and is safe to call twice.
func writeCookieFile(runtimeDir string, records []cookieRecord) (path string, cleanup func(), err error) {
	dir, err := os.MkdirTemp(runtimeDir, cookieDirPrefix)
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	if err := os.Chmod(dir, 0o700); err != nil {
		cleanup()
		return "", nil, err
	}
	var b strings.Builder
	b.WriteString("# Netscape HTTP Cookie File\n")
	for _, c := range records {
		if strings.ContainsAny(c.Name+c.Value+c.Domain+c.Path, "\t\r\n") || c.Domain == "" || c.Name == "" {
			continue
		}
		domain := c.Domain
		if c.HTTPOnly {
			domain = "#HttpOnly_" + domain
		}
		sub := "FALSE"
		if strings.HasPrefix(c.Domain, ".") {
			sub = "TRUE"
		}
		cpath := c.Path
		if cpath == "" {
			cpath = "/"
		}
		secure := "FALSE"
		if c.Secure {
			secure = "TRUE"
		}
		b.WriteString(strings.Join([]string{domain, sub, cpath, secure, strconv.FormatInt(max(c.Expires, 0), 10), c.Name, c.Value}, "\t") + "\n")
	}
	path = filepath.Join(dir, "cookies.txt")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// sweepCookieFiles removes cookie folders a crashed daemon left behind.
func sweepCookieFiles(runtimeDir string) {
	matches, _ := filepath.Glob(filepath.Join(runtimeDir, cookieDirPrefix+"*"))
	for _, m := range matches {
		_ = os.RemoveAll(m)
	}
}
