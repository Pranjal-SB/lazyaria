package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/desktop"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
)

// desktopSetup isolates the XDG dirs, fakes xdg-mime and gives the command a
// real file to name as the running binary.
func desktopSetup(t *testing.T) (apps, exe string) {
	t.Helper()
	isolate(t)
	testutil.FakeXDG(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("FAKE_XDG_SYSTEM", "")
	t.Setenv("DISPLAY", ":0")
	bin := t.TempDir()
	exe = filepath.Join(bin, "lazyaria")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := executable
	executable = func() (string, error) { return exe, nil }
	t.Cleanup(func() { executable = old })
	oldEnv := desktopEnv
	desktopEnv = func() browser.Env { e := browser.EnvFromOS(); e.GOOS = "linux"; return e }
	t.Cleanup(func() { desktopEnv = oldEnv })
	return filepath.Join(os.Getenv("XDG_DATA_HOME"), "applications"), exe
}

func TestDesktopHelp(t *testing.T) {
	code, out, errOut := run(t, Desktop, "", "-h")
	if code != 0 || !strings.HasPrefix(out, "usage: lazyaria desktop") || errOut != "" {
		t.Fatalf("code %d, stdout %q, stderr %q; want the usage on stdout", code, out, errOut)
	}
	if code, _, _ := run(t, Desktop, ""); code != 2 {
		t.Fatalf("no args: code %d", code)
	}
}

func TestDesktopUnsupported(t *testing.T) {
	apps, _ := desktopSetup(t)
	desktopEnv = func() browser.Env { e := browser.EnvFromOS(); e.GOOS = "darwin"; return e }
	code, _, errOut := run(t, Desktop, "", "install")
	if code != 1 || !strings.Contains(errOut, "lazyaria desktop: not supported on this platform yet") {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if _, err := os.Stat(apps); err == nil {
		t.Fatal("wrote files")
	}
}

func TestDesktopBadPart(t *testing.T) {
	desktopSetup(t)
	code, _, errOut := run(t, Desktop, "", "install", "foo")
	if code != 2 || !strings.Contains(errOut, `unknown part "foo"`) {
		t.Fatalf("code %d, %q", code, errOut)
	}
}

func TestDesktopInstallStatusUninstall(t *testing.T) {
	apps, _ := desktopSetup(t)
	if code, _, errOut := run(t, Desktop, "", "install"); code != 0 {
		t.Fatalf("install %d: %s", code, errOut)
	}
	for _, f := range []string{browser.DesktopAppID, browser.DesktopLinksID} {
		if _, err := os.Stat(filepath.Join(apps, f)); err != nil {
			t.Fatal(err)
		}
	}
	code, out, _ := run(t, Desktop, "", "status")
	if code != 0 || !strings.Contains(out, "✓ app entry") || !strings.Contains(out, "✓ magnet and .torrent links") {
		t.Fatalf("status %d:\n%s", code, out)
	}
	_, out, _ = run(t, Desktop, "", "status", "--json", "links")
	var st []desktop.Status
	if err := json.Unmarshal([]byte(out), &st); err != nil || len(st) != 1 || st[0].State != desktop.Default {
		t.Fatalf("json %v: %s", err, out)
	}
	if code, _, errOut := run(t, Desktop, "", "uninstall"); code != 0 {
		t.Fatalf("uninstall %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(apps, browser.DesktopAppID)); err == nil {
		t.Fatal("app file left")
	}
	code, out, _ = run(t, Desktop, "", "status")
	if code != 0 || strings.Count(out, "○") != 2 {
		t.Fatalf("status %d:\n%s", code, out)
	}
}

func TestDesktopStatusBroken(t *testing.T) {
	desktopSetup(t)
	if code, _, errOut := run(t, Desktop, "", "install", "app"); code != 0 {
		t.Fatalf("install %d: %s", code, errOut)
	}
	exe, _ := executable()
	os.Remove(exe)
	code, out, _ := run(t, Desktop, "", "status")
	if code != 1 || !strings.Contains(out, "✗") {
		t.Fatalf("status %d:\n%s", code, out)
	}
}

func TestDesktopInstallLinksNoXdgMime(t *testing.T) {
	apps, _ := desktopSetup(t)
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	code, _, errOut := run(t, Desktop, "", "install", "links")
	if code != 1 || !strings.Contains(errOut, desktop.ErrNoXdgMime.Error()) {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(apps, browser.DesktopLinksID)); err != nil {
		t.Fatal(err)
	}
}

func TestTUIDesktop(t *testing.T) {
	desktopSetup(t)
	d := newTUIDesktop()
	if d == nil || !d.Session() {
		t.Fatalf("setup %v, want one with a session", d)
	}
	if _, err := d.Install(desktop.App); err != nil {
		t.Fatal(err)
	}
	if st := d.Status(); len(st) != 2 || st[0].State != desktop.Installed {
		t.Fatalf("status %+v", st)
	}
	desktopEnv = func() browser.Env { e := browser.EnvFromOS(); e.GOOS = "windows"; return e }
	if newTUIDesktop() != nil {
		t.Fatal("not a nil interface where unsupported")
	}
}
