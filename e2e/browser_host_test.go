//go:build e2e && linux

package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

func origin() string { return "chrome-extension://" + browser.ChromiumID() + "/" }

// nmHost runs `lazyaria nm-host args...` with the framed messages on stdin
// and returns the first n replies, then lets the host end.
func (e *env) nmHost(n int, args []string, msgs ...any) (replies []browser.Reply, stdout []byte, code int) {
	e.t.Helper()
	var in bytes.Buffer
	for _, m := range msgs {
		if err := browser.WriteMessage(&in, m); err != nil {
			e.t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, bin, append([]string{"nm-host"}, args...)...)
	c.Env = e.vars
	c.Stdin = &in
	var out, errOut bytes.Buffer
	c.Stdout, c.Stderr = &out, &errOut
	err := c.Run()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	stdout = out.Bytes()
	r := bytes.NewReader(stdout)
	for range n {
		b, err := browser.ReadMessage(r)
		if err != nil {
			break
		}
		var rep browser.Reply
		if err := json.Unmarshal(b, &rep); err != nil {
			e.t.Fatalf("reply %q: %v", b, err)
		}
		replies = append(replies, rep)
	}
	return replies, stdout, code
}

func TestNMHostCaptureEndToEnd(t *testing.T) {
	t.Parallel()
	data := payload(256<<10, 0x63)
	srv := cookieServer(t, data)
	e := newEnv(t, fastPoll)
	e.ok("status") // start the daemon first, so it does not inherit the host's pipes
	hello := map[string]any{"type": "hello", "protocol": 1, "version": "0.2.0"}
	capture := map[string]any{"type": "capture", "protocol": 1, "version": "0.2.0", "capture": daemon.CaptureParams{
		URL: srv.URL + "/f.bin", Cookie: secretCookie, NameHint: "f.bin", Size: int64(len(data)), Browser: "chromium"}}
	reps, _, code := e.nmHost(2, []string{origin(), "--parent-window=0"}, hello, capture)
	if code != 0 || len(reps) != 2 {
		t.Fatalf("exit %d, replies %+v", code, reps)
	}
	if !reps[0].OK || reps[0].Protocol != 1 {
		t.Fatalf("hello reply %+v", reps[0])
	}
	if !reps[1].OK || reps[1].Outcome != daemon.OutcomeStarted || reps[1].Item == nil || reps[1].Item.Token == "" {
		t.Fatalf("capture reply %+v (%+v)", reps[1], reps[1].Error)
	}
	var j *store.Job
	waitFor(t, time.Minute, "the capture to finish", func() bool {
		for _, x := range e.jobs() {
			if x.Num == reps[1].Item.Num {
				j = x
			}
		}
		return j != nil && (j.State == store.Done || j.State == store.Error)
	})
	if j.State != store.Done {
		t.Fatalf("job ended %s (%s)", j.State, deref(j.ErrorMsg))
	}
	checkFile(t, j, data)
}

func TestNMHostWrongOriginEndToEnd(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	hello := map[string]any{"type": "hello", "protocol": 1, "version": "0.2.0"}
	for _, args := range [][]string{nil, {"chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/"}} {
		_, out, code := e.nmHost(1, args, hello)
		if code != 1 || len(out) != 0 {
			t.Errorf("%v: exit %d, stdout %q; want 1 and nothing", args, code, out)
		}
	}
}

// devKey reads the dev signing key that ChromiumKey is the public half of.
func devKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	home, _ := os.UserHomeDir()
	b, err := os.ReadFile(filepath.Join(home, ".local", "share", "lazyaria-dev", "crx-key.pem"))
	if err != nil {
		t.Skipf("no dev CRX key: %v", err)
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		t.Skip("dev CRX key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		rk, err2 := x509.ParsePKCS1PrivateKey(blk.Bytes)
		if err2 != nil {
			t.Skipf("dev CRX key: %v", err)
		}
		return rk
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		t.Skip("dev CRX key is not RSA")
	}
	return rk
}

// packFixture zips testdata/ext-fixture with the public key added to its
// manifest and signs it with key.
func packFixture(t *testing.T, key *rsa.PrivateKey) []byte {
	t.Helper()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for _, name := range []string{"manifest.json", "background.js"} {
		b, err := os.ReadFile(filepath.Join("testdata", "ext-fixture", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "manifest.json" {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			m["key"] = browser.ChromiumKey
			b, _ = json.Marshal(m)
		}
		w, _ := zw.Create(name)
		w.Write(b)
	}
	zw.Close()
	out, err := crx.Pack(zb.Bytes(), key)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Needs a local Chromium and the dev key, so CI skips it. It installs the
// fixture extension through the External Extensions file, starts Chromium
// on a throwaway profile, and expects the extension to show up connected.
func TestBrowserCRXInstall(t *testing.T) {
	if os.Getenv("E2E_BROWSER") != "1" {
		t.Skip("set E2E_BROWSER=1 to run a real browser")
	}
	chromium, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("chromium is not installed")
	}
	key := devKey(t)
	e := newEnv(t, "")
	crxFile := filepath.Join(t.TempDir(), "fixture.crx")
	if err := os.WriteFile(crxFile, packFixture(t, key), 0o600); err != nil {
		t.Fatal(err)
	}
	// Chromium must find a profile folder before install can write into it.
	udd := filepath.Join(e.root, "cfg", "chromium")
	if err := os.MkdirAll(udd, 0o700); err != nil {
		t.Fatal(err)
	}
	bindir := t.TempDir()
	if err := os.Symlink(chromium, filepath.Join(bindir, "chromium")); err != nil {
		t.Fatal(err)
	}
	e.vars[0] = "PATH=" + bindir + ":" + os.Getenv("PATH")
	out := e.ok("browser", "install", "--crx", crxFile, "chromium")
	if !strings.Contains(out, "restart Chromium to finish") {
		t.Fatalf("install said %q", out)
	}

	args := []string{"--user-data-dir=" + udd, "--no-first-run", "--no-default-browser-check", "--password-store=basic", "--headless=new", "about:blank"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, chromium, args...)
	cmd.Env = e.vars
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Kill only the process group this test started.
	stop := func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		cmd.Wait()
	}
	t.Cleanup(stop)

	id := browser.ChromiumID()
	waitFor(t, 30*time.Second, "Preferences to list the extension", func() bool {
		b, err := os.ReadFile(filepath.Join(udd, "Default", "Preferences"))
		return err == nil && bytes.Contains(b, []byte(`"`+id+`"`))
	})
	var status []browser.Status
	waitFor(t, 10*time.Second, "status to say connected", func() bool {
		status = nil
		return json.Unmarshal([]byte(e.ok("browser", "status", "--json")), &status) == nil &&
			len(status) == 1 && status[0].State == browser.Connected
	})
	// The extension's hello reached the host through the wrapper.
	waitFor(t, 20*time.Second, "the extension to store the host's reply", func() bool {
		found := false
		filepath.WalkDir(filepath.Join(udd, "Default", "Local Extension Settings", id), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(`protocol`)) {
					found = true
				}
			}
			return nil
		})
		return found
	})
}
