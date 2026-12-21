package cli

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
)

// browserSetup isolates HOME, puts a fake chromium on PATH with a profile
// dir, and returns a CRX file that verifies.
func browserSetup(t *testing.T) (crxFile string) {
	t.Helper()
	p := isolate(t)
	t.Setenv("XDG_DATA_HOME", filepath.Join(p.StateDir, "..", "data"))
	bin := t.TempDir()
	script := filepath.Join(bin, "chromium")
	os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", bin)
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if err := os.MkdirAll(filepath.Join(cfg, "chromium", "Default"), 0o755); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	old := browser.ExpectedID
	browser.ExpectedID = func() string { return crx.IDFromKey(der) }
	t.Cleanup(func() { browser.ExpectedID = old })
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	f, _ := zw.Create("manifest.json")
	f.Write([]byte(`{"version":"0.2.0"}`))
	zw.Close()
	data, err := crx.Pack(zb.Bytes(), key)
	if err != nil {
		t.Fatal(err)
	}
	crxFile = filepath.Join(t.TempDir(), "x.crx")
	os.WriteFile(crxFile, data, 0o644)
	oldExe := executable
	executable = func() (string, error) { return script, nil }
	t.Cleanup(func() { executable = oldExe })
	return crxFile
}

func TestBrowserInstallOutput(t *testing.T) {
	crxFile := browserSetup(t)
	code, out, errOut := run(t, Browser, "", "install", "--crx", crxFile)
	if code != 0 || !strings.Contains(out, "restart Chromium to finish") {
		t.Fatalf("exit %d\nout: %s\nerr: %s", code, out, errOut)
	}
	code, out, _ = run(t, Browser, "", "status")
	if code != 0 || !strings.Contains(out, "Chromium") {
		t.Fatalf("status exit %d: %s", code, out)
	}
	code, out, _ = run(t, Browser, "", "uninstall")
	if code != 0 || strings.Contains(out, "Broken") {
		t.Fatalf("uninstall exit %d: %s", code, out)
	}
	if _, st, _ := run(t, Browser, "", "status", "--json"); !strings.Contains(st, `"not_connected"`) {
		t.Errorf("after uninstall: %s", st)
	}
}

func TestBrowserStatusJSON(t *testing.T) {
	crxFile := browserSetup(t)
	run(t, Browser, "", "install", "--crx", crxFile)
	code, out, errOut := run(t, Browser, "", "status", "--json")
	var st []browser.Status
	if err := json.Unmarshal([]byte(out), &st); err != nil || code != 0 {
		t.Fatalf("exit %d: %v\n%s\n%s", code, err, out, errOut)
	}
	if len(st) != 1 || st[0].ID != "chromium" || st[0].State != browser.Restart || !st[0].Tested {
		t.Fatalf("status = %+v", st)
	}
}

func TestBrowserNoneFound(t *testing.T) {
	isolate(t)
	t.Setenv("PATH", t.TempDir())
	code, _, errOut := run(t, Browser, "", "status")
	if code != exitOK || !strings.Contains(errOut, "lazyaria browser: no supported browser found (looked for: Chromium, Helium, Chrome, Brave, Vivaldi, Firefox, Zen)") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if code, _, _ := run(t, Browser, "", "install"); code != exitRuntime {
		t.Errorf("install exit %d", code)
	}
}

func TestBrowserBrokenExits1(t *testing.T) {
	crxFile := browserSetup(t)
	run(t, Browser, "", "install", "--crx", crxFile)
	os.Remove(browser.CRXPath(browser.EnvFromOS()))
	if code, out, _ := run(t, Browser, "", "status"); code != exitRuntime || !strings.Contains(out, "✗") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestDoctorBrowserRows(t *testing.T) {
	crxFile := browserSetup(t)
	code, m := doctorJSON(t)
	row := m["browser: Chromium"]
	if !row.OK || !strings.Contains(row.Hint, "browser install") {
		t.Fatalf("not connected row = %+v (exit %d)", row, code)
	}
	if _, out, _ := run(t, Doctor, ""); !strings.Contains(out, "○ browser: Chromium") {
		t.Errorf("a browser never connected should get the hollow mark:\n%s", out)
	}
	run(t, Browser, "", "install", "--crx", crxFile)
	os.Remove(browser.CRXPath(browser.EnvFromOS()))
	code, m = doctorJSON(t)
	if row := m["browser: Chromium"]; row.OK || code != 1 {
		t.Fatalf("broken row = %+v, exit %d", row, code)
	}
}

func TestBrowserUsage(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{{}, {"frobnicate"}, {"status", "chromium"}, {"install", "netscape"}} {
		if code, _, _ := run(t, Browser, "", args...); code != exitUsage {
			t.Errorf("%v exit %d, want %d", args, code, exitUsage)
		}
	}
}

// A development build has no extension to connect with, so the TUI does not offer it.
func TestTUIBrowsersDevBuildOffersNone(t *testing.T) {
	browserSetup(t)
	tb := tuiBrowsers{browser.EnvFromOS()}
	old := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = old })
	for v, want := range map[string]bool{"0.2.0": true, "dev": false} {
		buildinfo.Version = v
		if st := tb.Status(); len(st) != 1 || st[0].Offer != want {
			t.Fatalf("version %s: %+v, want offer %v", v, st, want)
		}
	}
}
