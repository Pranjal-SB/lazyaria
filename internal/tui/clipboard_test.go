package tui

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func TestClipboardBackend(t *testing.T) {
	env := func(vars ...string) func(string) string {
		return func(k string) string {
			for i := 0; i+1 < len(vars); i += 2 {
				if vars[i] == k {
					return vars[i+1]
				}
			}
			return ""
		}
	}
	tools := func(have ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			if slices.Contains(have, name) {
				return "/usr/bin/" + name, nil
			}
			return "", exec.ErrNotFound
		}
	}
	for _, tc := range []struct {
		name, mode string
		env        func(string) string
		tools      func(string) (string, error)
		dumb       bool
		want       string
	}{
		{"wayland", "auto", env("WAYLAND_DISPLAY", "wayland-0", "DISPLAY", ":0"), tools("wl-copy", "xclip"), false, "wl-copy"},
		{"wayland without wl-copy", "auto", env("WAYLAND_DISPLAY", "wayland-0", "DISPLAY", ":0"), tools("xclip"), false, "xclip"},
		{"x11", "auto", env("DISPLAY", ":0"), tools("wl-copy", "xclip"), false, "xclip"},
		{"x11 without xclip", "auto", env("DISPLAY", ":0"), tools(), false, "osc52"},
		{"ssh", "auto", env(), tools("wl-copy", "xclip"), false, "osc52"},
		{"dumb terminal over ssh", "auto", env(), tools(), true, ""},
		{"off", "off", env("WAYLAND_DISPLAY", "wayland-0"), tools("wl-copy"), false, ""},
		{"osc52 asked", "osc52", env("WAYLAND_DISPLAY", "wayland-0"), tools("wl-copy"), false, "osc52"},
		{"osc52 on a dumb terminal", "osc52", env(), tools(), true, ""},
		{"xclip asked", "xclip", env(), tools(), false, "xclip"},
		{"wl-copy asked", "wl-copy", env(), tools(), true, "wl-copy"},
	} {
		if got := clipboardBackend(tc.mode, tc.env, tc.tools, tc.dumb); got != tc.want {
			t.Errorf("%s: backend %q, want %q", tc.name, got, tc.want)
		}
	}
}

// copyModel has j selected on the first tab and copies with mode.
func copyModel(t *testing.T, mode string, r *execRecorder, j *store.Job) Model {
	t.Helper()
	m := connectedModel(t, 90, 30, newFakeDaemon(j))
	m.o.Settings.UI.Clipboard = mode
	if r != nil {
		m.o.Exec = r.run
	}
	return m
}

func linkJob() *store.Job {
	j := job(16, "ubuntu.iso", store.Active, daemon.ActPause, daemon.ActRemove)
	j.URIs, j.Dir = []string{"https://example.com/ubuntu.iso"}, "/home/me/Downloads"
	return j
}

func TestCopyLinkOSC52(t *testing.T) {
	o := options(t, newFakeDaemon(linkJob()))
	o.Settings.UI.Clipboard = "osc52"
	u := startTUI(t, o, 120, 32)
	u.waitFor(t, textEngine)
	u.Send(key("y"))
	want := []byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("https://example.com/ubuntu.iso")))
	var seen []byte
	teatest.WaitFor(t, u.Output(), func(b []byte) bool {
		seen = append(seen, b...)
		return bytes.Contains(seen, want)
	}, teatest.WithDuration(5*time.Second))
	u.waitFor(t, "Sent the link to the terminal's clipboard")
	u.quit(t)
}

func TestCopyViaWlCopy(t *testing.T) {
	var stdin []byte
	r := &execRecorder{}
	m := copyModel(t, "wl-copy", nil, linkJob())
	m.o.Exec = func(c *exec.Cmd) error {
		stdin, _ = io.ReadAll(c.Stdin)
		return r.run(c)
	}
	m = press(t, m, key("y"))
	if !slices.EqualFunc(r.args, [][]string{{"wl-copy"}}, slices.Equal) || string(stdin) != "https://example.com/ubuntu.iso" {
		t.Fatalf("ran %q with %q on stdin", r.args, stdin)
	}
	if m.toast.text != "Copied the link" {
		t.Fatalf("toast %+v", m.toast)
	}
	r.err = errors.New("exit status 1")
	if m = press(t, m, key("y")); !m.toast.bad {
		t.Fatalf("a failed copy gave toast %+v", m.toast)
	}
}

func TestCopyOff(t *testing.T) {
	r := &execRecorder{}
	m := press(t, copyModel(t, "off", r, linkJob()), key("y"))
	if len(r.args) > 0 || m.toast.text != "Copying is off (ui.clipboard)" {
		t.Fatalf("ran %q, toast %+v", r.args, m.toast)
	}
}

// Text from a server never reaches the clipboard command with control
// characters in it, which a terminal or a paste could act on.
func TestCopyStripsControls(t *testing.T) {
	var stdin []byte
	j := linkJob()
	j.URIs = []string{"https://example.com/a\x1b]52;c;evil\x07b\r\n.iso"}
	m := copyModel(t, "xclip", nil, j)
	m.o.Exec = func(c *exec.Cmd) error { stdin, _ = io.ReadAll(c.Stdin); return nil }
	press(t, m, key("y"))
	if string(stdin) != "https://example.com/a]52;c;evilb.iso" {
		t.Fatalf("copied %q", stdin)
	}
}

// A link's user name and password never reach the clipboard.
func TestCopyLinkDropsUserinfo(t *testing.T) {
	var stdin []byte
	j := linkJob()
	j.URIs = []string{"https://me:s3cretpass@example.com/ubuntu.iso"}
	m := copyModel(t, "xclip", nil, j)
	m.o.Exec = func(c *exec.Cmd) error { stdin, _ = io.ReadAll(c.Stdin); return nil }
	press(t, m, key("y"))
	if string(stdin) != "https://example.com/ubuntu.iso" {
		t.Fatalf("copied %q", stdin)
	}
}

func TestCopyPathFinished(t *testing.T) {
	var got []string
	run := func(c *exec.Cmd) error { b, _ := io.ReadAll(c.Stdin); got = append(got, string(b)); return nil }
	done := job(9, "paper.pdf", store.Done, daemon.ActRemove, daemon.ActOpen)
	done.Dir, done.Path = "/home/me/Downloads", "/home/me/Downloads/paper.1.pdf"
	m := copyModel(t, "xclip", nil, done)
	m.o.Exec = run
	m = press(t, update(m, key("3")), key("Y"))
	if m.toast.text != "Copied the path" {
		t.Fatalf("toast %+v", m.toast)
	}
	m = copyModel(t, "xclip", nil, linkJob()) // unfinished: the folder
	m.o.Exec = run
	press(t, m, key("Y"))
	if want := []string{"/home/me/Downloads/paper.1.pdf", "/home/me/Downloads"}; !slices.Equal(got, want) {
		t.Fatalf("copied %q, want %q", got, want)
	}
}

func TestCopyNoLinkTorrent(t *testing.T) {
	j := linkJob()
	j.Kind, j.URIs = "torrent", nil
	r := &execRecorder{}
	m := press(t, copyModel(t, "xclip", r, j), key("y"))
	if len(r.args) > 0 || m.toast.text != "This download has no link" {
		t.Fatalf("ran %q, toast %+v", r.args, m.toast)
	}
}
