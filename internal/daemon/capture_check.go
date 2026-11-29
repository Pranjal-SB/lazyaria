package daemon

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Limits on what a page can make a capture carry. A page names its own
// download, so every field is checked here and nowhere else.
const (
	maxCaptureURL    = 8 << 10
	maxCaptureUA     = 512
	maxCaptureCookie = 16 << 10
	maxCaptureHint   = 1024
	maxCaptureSize   = 1 << 50
)

var captureBrowser = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

func badField(field, format string, a ...any) error {
	return &BadRequestError{fmt.Errorf("%s %s", field, fmt.Sprintf(format, a...))}
}

// checkCapture refuses a capture a field of which breaks the rules and
// normalizes Size. The error names the field.
func checkCapture(p *CaptureParams) error {
	for _, f := range []struct{ name, v string }{
		{"url", p.URL}, {"referer", p.Referer}, {"user_agent", p.UserAgent},
		{"cookie", p.Cookie}, {"name_hint", p.NameHint}, {"browser", p.Browser},
	} {
		for i := 0; i < len(f.v); i++ {
			if c := f.v[i]; c < 0x20 || c == 0x7f {
				return badField(f.name, "contains a control character; it was refused")
			}
		}
	}
	if p.URL == "" {
		return badField("url", "is required")
	}
	if len(p.URL) >= maxCaptureURL {
		return badField("url", "is longer than %d bytes", maxCaptureURL-1)
	}
	u, err := url.Parse(p.URL)
	if err != nil {
		return badField("url", "is not a valid link")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ftp":
		if u.Host == "" {
			return badField("url", "has no host")
		}
	case "magnet":
		p.Cookie, p.NameHint = "", "" // a magnet link fetches no page and names its own files
	default:
		return badField("url", "must be an http, https, ftp or magnet link")
	}
	if p.Referer != "" {
		r, err := url.Parse(p.Referer)
		if err != nil || len(p.Referer) >= maxCaptureURL || (r.Scheme != "http" && r.Scheme != "https") || r.Host == "" {
			return badField("referer", "must be an http or https link under %d bytes", maxCaptureURL)
		}
	}
	switch {
	case len(p.UserAgent) > maxCaptureUA:
		return badField("user_agent", "is longer than %d bytes", maxCaptureUA)
	case len(p.Cookie) > maxCaptureCookie:
		return badField("cookie", "is longer than %d bytes", maxCaptureCookie)
	case len(p.NameHint) > maxCaptureHint:
		return badField("name_hint", "is longer than %d bytes", maxCaptureHint)
	case !captureBrowser.MatchString(p.Browser):
		return badField("browser", "must be a short lower-case name such as chromium")
	case p.Size > maxCaptureSize:
		return &BadRequestError{errors.New("size is larger than any download")}
	}
	if p.Size < 0 {
		p.Size = 0 // Firefox reports -1 for an unknown size
	}
	return nil
}
