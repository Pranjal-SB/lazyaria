package tui

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// linkSchemes are the only links the details pane makes clickable.
var linkSchemes = []string{"http", "https", "ftp", "sftp", "file"}

// hostname names this machine in file links, so a terminal on another
// host (over ssh) does not open a local path of the same name. A var so
// tests can fix it.
var hostname = sync.OnceValue(func() string { h, _ := os.Hostname(); return h })

// safeLink is raw as an OSC 8 target, without its credentials. Only a
// link in linkSchemes qualifies, and none holding a control character or
// invalid UTF-8, which could end the escape sequence and start another.
func safeLink(raw string) (string, bool) {
	if !utf8.ValidString(raw) || strings.ContainsFunc(raw, unicode.IsControl) {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || !slices.Contains(linkSchemes, strings.ToLower(u.Scheme)) {
		return "", false
	}
	u.User = nil
	return u.String(), true
}

// fileLink is a file://<host><path> link to a local path.
func fileLink(p string) (string, bool) {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") { // a Windows drive path
		p = "/" + p
	}
	return safeLink((&url.URL{Scheme: "file", Host: hostname(), Path: p}).String())
}
