// Package desktop installs lazyaria's desktop integration on Linux and
// FreeBSD: an app list entry, and a hidden entry that opens magnet links and
// .torrent files. Everything lives under the user's XDG data dir.
package desktop

import (
	"fmt"
	"path/filepath"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// Part is one piece of the integration.
type Part string

const (
	App   Part = "app"
	Links Part = "links"
)

// State is how a part is set up.
type State string

const (
	Installed    State = "installed"   // app entry present
	Default      State = "default"     // links: lazyaria opens them
	NotDefault   State = "not_default" // links: files present, another app (or none) opens them
	NotInstalled State = "not_installed"
	Broken       State = "broken" // a file of ours runs a binary that is gone
)

// Status is one row of `desktop status` and of doctor.
type Status struct {
	Part   Part   `json:"part"`
	Name   string `json:"name"` // "app entry" | "magnet and .torrent links"
	State  State  `json:"state"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
}

// Supported reports whether this OS has desktop entries.
func Supported(e browser.Env) bool { return e.GOOS == "linux" || e.GOOS == "freebsd" }

// Session reports whether a graphical session is running.
func Session(e browser.Env) bool {
	return e.Getenv("DISPLAY") != "" || e.Getenv("WAYLAND_DISPLAY") != ""
}

// ParsePart reads a part name from the command line.
func ParsePart(s string) (Part, error) {
	switch Part(s) {
	case App, Links:
		return Part(s), nil
	}
	return "", fmt.Errorf("unknown part %q (use app or links)", s)
}

// dataHome is $XDG_DATA_HOME, default $HOME/.local/share.
func dataHome(e browser.Env) string {
	if d := e.Getenv("XDG_DATA_HOME"); d != "" {
		return d
	}
	return filepath.Join(e.Getenv("HOME"), ".local", "share")
}

// AppsDir is $XDG_DATA_HOME/applications (default $HOME/.local/share).
func AppsDir(e browser.Env) string { return filepath.Join(dataHome(e), "applications") }

func iconsDir(e browser.Env) string { return filepath.Join(dataHome(e), "icons", "hicolor") }

func (p Part) file(e browser.Env) string {
	if p == Links {
		return filepath.Join(AppsDir(e), browser.DesktopLinksID)
	}
	return filepath.Join(AppsDir(e), browser.DesktopAppID)
}

func (p Part) name() string {
	if p == Links {
		return "magnet and .torrent links"
	}
	return "app entry"
}

func (p Part) entry(exe string) (string, error) {
	if p == Links {
		return linksEntry(exe)
	}
	return appEntry(exe)
}

// parts defaults to both, App first.
func parts(ps []Part) []Part {
	if len(ps) == 0 {
		return []Part{App, Links}
	}
	return ps
}
