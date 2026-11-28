package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// Goldens must not depend on the machine that runs them.
func init() { hostname = func() string { return "box" } }

func TestSafeLinkSchemes(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://e.example/a.iso":     true,
		"http://e.example/a.iso":      true,
		"HTTPS://e.example/a.iso":     true,
		"ftp://e.example/a.iso":       true,
		"sftp://e.example/a.iso":      true,
		"file:///home/me/a.iso":       true,
		"javascript:alert(1)":         false,
		"data:text/html,<b>x</b>":     false,
		"magnet:?xt=urn:btih:abc":     false,
		"/home/me/a.iso":              false,
		"":                            false,
		"https://e.example/%zz":       false,
		"vbscript:msgbox":             false,
		"https://e.example/a b?c=d#e": true,
	} {
		if _, ok := safeLink(raw); ok != want {
			t.Errorf("safeLink(%q) ok = %v, want %v", raw, ok, want)
		}
	}
}

func TestSafeLinkRejectsControls(t *testing.T) {
	for _, raw := range []string{
		"https://e.example/a\x1b]8;;https://evil.example\x07",
		"https://e.example/a\x07",
		"https://e.example/a\u009c",
		"https://e.example/a\x9c", // not UTF-8: an 8-bit terminal reads it as a string end
		"https://e.example/a\nb",
		"https://e.example/a\x7f",
	} {
		if link, ok := safeLink(raw); ok {
			t.Errorf("safeLink(%q) = %q, want no link", raw, link)
		}
	}
}

func TestSafeLinkDropsUserinfo(t *testing.T) {
	link, ok := safeLink("https://user:secret@e.example/a.iso")
	if !ok || link != "https://e.example/a.iso" {
		t.Fatalf("safeLink = %q, %v; want the link without credentials", link, ok)
	}
}

func TestFileLinkHasHost(t *testing.T) {
	link, ok := fileLink("/home/me/a b.iso")
	if want := "file://box/home/me/a%20b.iso"; !ok || link != want {
		t.Fatalf("fileLink = %q, %v; want %q", link, ok, want)
	}
}

// A done job links its file and its source; with links off there are none.
func TestDetailsLinks(t *testing.T) {
	j := progressJob(9, "paper.pdf", store.Done, "done", 10, 10, 0, 0)
	j.URIs = []string{"https://user:secret@e.example/paper.pdf"}
	j.Path = "/home/me/Downloads/paper.pdf"
	o := detailOpts{width: 60, links: true, now: time.Now()}
	got := renderDetails(NewTheme("unicode"), daemon.Details{Job: j}, o)
	for _, want := range []string{"\x1b]8;;file://box/home/me/Downloads/paper.pdf\x07", "\x1b]8;;https://e.example/paper.pdf\x07"} {
		if !strings.Contains(got, want) {
			t.Errorf("details lack %q:\n%q", want, got)
		}
	}
	if strings.Contains(got, "secret") {
		t.Errorf("details show the password:\n%q", got)
	}
	o.links = false
	if got := renderDetails(NewTheme("unicode"), daemon.Details{Job: j}, o); strings.Contains(got, "\x1b]8") {
		t.Errorf("links with links off:\n%q", got)
	}
}
