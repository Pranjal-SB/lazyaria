package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

type checkRow struct {
	Check  string `json:"check"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
	Hint   string `json:"hint"`
	State  string `json:"state"`
}

func doctorJSON(t *testing.T, args ...string) (int, map[string]checkRow) {
	t.Helper()
	code, out, errOut := run(t, Doctor, "", append([]string{"--json"}, args...)...)
	var rows []checkRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("doctor --json: %v\n%s\n%s", err, out, errOut)
	}
	m := map[string]checkRow{}
	for _, r := range rows {
		m[r.Check] = r
	}
	return code, m
}

func TestDoctorChecks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("os-release is linux only")
	}
	isolate(t)
	osr := filepath.Join(t.TempDir(), "os-release")
	os.WriteFile(osr, []byte("NAME=\"Arch Linux\"\nID=arch\n"), 0o600)
	old := osReleasePath
	osReleasePath = osr
	t.Cleanup(func() { osReleasePath = old })
	t.Setenv("PATH", "")
	t.Setenv("https_proxy", "http://user:secret@proxy:3128")

	code, m := doctorJSON(t)
	if code != 1 {
		t.Errorf("exit %d, want 1 with a failing check", code)
	}
	a, ok := m["aria2c"]
	if !ok || a.OK || !strings.Contains(a.Fix, "sudo pacman -S aria2") {
		t.Errorf("aria2c row = %+v", a)
	}
	for _, name := range []string{"runtime dir", "socket", "daemon", "database", "download dir", "xattr", "logind", "terminal", "proxy", "tls", "yt-dlp", "js runtime", "yt-dlp-ejs", "ffmpeg", "notify-send", "wl-paste"} {
		if _, ok := m[name]; !ok {
			t.Errorf("missing check %q", name)
		}
	}
	p := m["proxy"]
	if !strings.Contains(p.Detail, "https_proxy") || strings.Contains(p.Detail, "secret") {
		t.Errorf("proxy row should name the var and hide the password: %+v", p)
	}
	if !m["yt-dlp"].OK {
		t.Error("optional tools never fail the doctor")
	}
}

func TestDoctorVideoRows(t *testing.T) {
	isolate(t)
	bin := t.TempDir()
	script := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script("yt-dlp", `if [ "$1" = "--version" ]; then echo 2020.01.01; exit 0; fi
echo '[debug] Optional libraries: yt_dlp_ejs-0.9.0'; exit 2`)
	script("node", "echo v22.1.0")
	t.Setenv("PATH", bin)
	_, m := doctorJSON(t)
	if y := m["yt-dlp"]; !y.OK || !strings.Contains(y.Detail, "2020.01.01") || y.Hint == "" || y.Fix != "" {
		t.Errorf("yt-dlp row = %+v, want an old-version fix", y)
	}
	if r := m["js runtime"]; !r.OK || !strings.Contains(r.Detail, "node 22.1.0") {
		t.Errorf("js runtime row = %+v", r)
	}
	if e := m["yt-dlp-ejs"]; !e.OK || e.Detail != "installed" {
		t.Errorf("yt-dlp-ejs row = %+v", e)
	}
}

func TestDoctorBTPortsAndRestart(t *testing.T) {
	f := startFake(t)
	t.Setenv("TERM", "xterm-256color")
	f.jobs = []*store.Job{{ID: "01JC0000000000000000000009", Kind: "magnet", State: store.Active}}
	code, m := doctorJSON(t, "--restart-engine")
	bt, ok := m["bt ports"]
	if !ok || !strings.Contains(bt.Detail, "6881-6999") || bt.Fix != "" || bt.Hint == "" || bt.State != "warn" {
		t.Errorf("bt ports row = %+v", bt)
	}
	if !m["daemon"].OK {
		t.Errorf("daemon row = %+v", m["daemon"])
	}
	if r := m["engine restart"]; !r.OK || r.State != "info" || code != 0 || f.restarts != 0 {
		t.Errorf("a healthy engine is not restarted: %+v, exit %d, restarts %d", r, code, f.restarts)
	}
	tls := m["tls"]
	if !tls.OK || !strings.Contains(tls.Detail, "restart") {
		t.Errorf("tls row = %+v", tls)
	}
}

func TestDoctorReportsKeyConflict(t *testing.T) {
	f := startFake(t)
	if _, m := doctorJSON(t); !m["keys"].OK {
		t.Errorf("keys row with no bindings = %+v", m["keys"])
	}
	f.mu.Lock()
	f.overrides["keys.quit"] = "J"
	f.overrides["keys.down"] = "J"
	f.mu.Unlock()
	k := func() checkRow { _, m := doctorJSON(t); return m["keys"] }()
	if k.OK || !strings.Contains(k.Detail, `"J" is bound to both down and quit`) || !strings.Contains(k.Fix, "config edit") {
		t.Errorf("keys row = %+v", k)
	}
}

func TestDoctorNoBTPortsWithoutTorrents(t *testing.T) {
	startFake(t)
	if _, m := doctorJSON(t); m["bt ports"].Check != "" {
		t.Errorf("bt ports shown with no torrents: %+v", m["bt ports"])
	}
}

func TestDoctorRestartFailure(t *testing.T) {
	f := startFake(t)
	f.engineState = "failed"
	f.restartErr = errors.New("aria2c exploded")
	_, m := doctorJSON(t, "--restart-engine")
	if r := m["engine restart"]; r.OK || !strings.Contains(r.Detail, "exploded") {
		t.Errorf("engine restart row = %+v", r)
	}
	if m["daemon"].OK {
		t.Errorf("a failed engine fails the daemon row: %+v", m["daemon"])
	}
}

func TestDoctorRestartUnreachable(t *testing.T) {
	isolate(t)
	_, m := doctorJSON(t, "--restart-engine")
	d := m["daemon"]
	if d.OK || !strings.Contains(d.Detail, "cannot reach") || strings.Contains(d.Fix, "stale socket") {
		t.Errorf("daemon row = %+v", d)
	}
}

func TestDoctorNoBrowserRow(t *testing.T) {
	e := browser.Env{Getenv: func(string) string { return "" }, LookPath: func(string) (string, error) { return "", os.ErrNotExist }, GOOS: "linux"}
	rows := checkBrowsers(e)
	if len(rows) != 1 || !rows[0].OK || !rows[0].Idle || !strings.Contains(rows[0].Detail, "no supported browser found") || rows[0].Hint == "" {
		t.Fatalf("rows: %+v", rows)
	}
}

func TestDoctorDesktopRows(t *testing.T) {
	desktopSetup(t)
	e := desktopEnv()
	const app, links = "desktop: app entry", "desktop: magnet and .torrent links"
	find := func(rows []checkDoc, name string) checkDoc {
		for _, r := range rows {
			if r.Check == name {
				return r
			}
		}
		t.Fatalf("no row %q in %v", name, rows)
		return checkDoc{}
	}
	rows := checkDesktop(e)
	if len(rows) != 2 {
		t.Fatalf("rows: %v", rows)
	}
	for _, n := range []string{app, links} {
		if r := find(rows, n); !r.OK || !r.Idle || r.Fix == "" {
			t.Fatalf("%s: %+v", n, r)
		}
	}
	if code, _, errOut := run(t, Desktop, "", "install"); code != 0 {
		t.Fatalf("install %d: %s", code, errOut)
	}
	rows = checkDesktop(e)
	for _, n := range []string{app, links} {
		if r := find(rows, n); !r.OK || r.Idle {
			t.Fatalf("%s: %+v", n, r)
		}
	}
	// another app takes the links over
	if err := os.WriteFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "mimeapps.list"),
		[]byte("[Default Applications]\nx-scheme-handler/magnet=other.desktop;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := find(checkDesktop(e), links); !r.OK || !r.Idle || r.Fix == "" {
		t.Fatalf("not default: %+v", r)
	}
	exe, _ := executable()
	os.Remove(exe)
	if r := find(checkDesktop(e), app); r.OK {
		t.Fatalf("broken: %+v", r)
	}
	e.GOOS = "darwin"
	if rows := checkDesktop(e); len(rows) != 0 {
		t.Fatalf("darwin: %v", rows)
	}
}

func TestDoctorMissingDownloadDir(t *testing.T) {
	isolate(t)
	_, m := doctorJSON(t)
	for _, name := range []string{"download dir", "xattr"} {
		if r := m[name]; !r.OK || r.State != "info" || strings.Contains(r.Detail, "no such file") {
			t.Errorf("%s row = %+v, want a neutral row", name, r)
		}
	}
}
