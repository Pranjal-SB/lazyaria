// Package update finds newer lazyaria releases on GitHub and, for a copy
// the install script put in place, swaps in the new binary.
//
// A check sends one request for the latest release, with the User-Agent
// "lazyaria/<version>" and nothing else about the machine or the user.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
)

const (
	defaultBase = "https://github.com/Pranjal-SB/lazyaria/releases"
	defaultAPI  = "https://api.github.com/repos/Pranjal-SB/lazyaria/releases"
	// BaseEnv points at another release server, as it does for install.sh.
	// Tests use it; with it set, the REST API fallback is off.
	BaseEnv = "LAZYARIA_BASE_URL"
)

// Client talks to the release server.
type Client struct {
	HTTP *http.Client
	Base string // Base/latest redirects to Base/tag/v<ver>; assets are under Base/download/v<ver>/
	API  string // REST API for the fallback and release notes; "" turns both off
}

var warnBase sync.Once

// New is the client for GitHub, or for the server in LAZYARIA_BASE_URL.
func New() *Client {
	c := &Client{Base: defaultBase, API: defaultAPI}
	if b := os.Getenv(BaseEnv); b != "" {
		if allowedBase(b) {
			c.Base, c.API = strings.TrimRight(b, "/"), ""
		} else {
			// New runs on every status call; say it once.
			warnBase.Do(func() { slog.Warn("ignoring "+BaseEnv+": it must be https, or http to this machine", "value", b) })
		}
	}
	c.HTTP = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: noDowngrade}
	return c
}

// allowedBase accepts an HTTPS server, or plain HTTP only on loopback,
// where nobody on the network can change the download.
func allowedBase(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
		return u.Scheme == "https" || u.Scheme == "http"
	}
	return u.Scheme == "https"
}

// noDowngrade follows redirects, but never from HTTPS to plain HTTP.
func noDowngrade(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("refusing a redirect from HTTPS to %s", req.URL.Redacted())
	}
	return nil
}

// NotesURL is the release page of version.
func (c *Client) NotesURL(version string) string { return c.Base + "/tag/v" + version }

var versionRE = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)$`)

// parseTag turns a release tag into a version. Pre-releases and anything
// else odd are refused, since the version goes into URLs and file checks.
func parseTag(tag string) (string, error) {
	m := versionRE.FindStringSubmatch(tag)
	if m == nil {
		return "", fmt.Errorf("unexpected release tag %q", tag)
	}
	return m[1], nil
}

// Latest is the version of the latest release, read from where
// releases/latest redirects, else from the REST API.
func (c *Client) Latest(ctx context.Context) (string, error) {
	v, err := c.latestRedirect(ctx)
	if err == nil || c.API == "" {
		return v, err
	}
	v, apiErr := c.latestAPI(ctx)
	if apiErr != nil {
		return "", fmt.Errorf("%w; the API fallback failed too: %w", err, apiErr)
	}
	return v, nil
}

func (c *Client) latestRedirect(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.Base+"/latest", nil)
	if err != nil {
		return "", err
	}
	hc := *c.HTTP
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := do(&hc, req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	_, tag, ok := strings.Cut(resp.Header.Get("Location"), "/releases/tag/")
	if resp.StatusCode/100 != 3 || !ok {
		return "", fmt.Errorf("%s answered %s without a release tag", req.URL.Redacted(), resp.Status)
	}
	return parseTag(tag)
}

func (c *Client) latestAPI(ctx context.Context) (string, error) {
	var r struct {
		Tag string `json:"tag_name"`
	}
	if err := c.getJSON(ctx, c.API+"/latest", &r); err != nil {
		return "", err
	}
	return parseTag(r.Tag)
}

// Notes is the release notes of version, as written on GitHub.
func (c *Client) Notes(ctx context.Context, version string) (string, error) {
	if c.API == "" {
		return "", errors.New("release notes are not available from this server")
	}
	var r struct {
		Body string `json:"body"`
	}
	if err := c.getJSON(ctx, c.API+"/tags/v"+version, &r); err != nil {
		return "", err
	}
	return r.Body, nil
}

func (c *Client) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	b, err := c.fetch(req, 1<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// get downloads url, refusing more than limit bytes.
func (c *Client) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return c.fetch(req, limit)
}

func (c *Client) fetch(req *http.Request, limit int64) ([]byte, error) {
	resp, err := do(c.HTTP, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", req.URL.Redacted(), resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("%s is larger than %d bytes", req.URL.Redacted(), limit)
	}
	return b, err
}

// do sends req with the only identifying header lazyaria sends.
func do(hc *http.Client, req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", "lazyaria/"+buildinfo.Version)
	return hc.Do(req)
}
