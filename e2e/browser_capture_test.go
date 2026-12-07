//go:build e2e && linux

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// capSite is a page that downloads /dl?id=1 from script after 500 ms. The
// file needs the cookie the page sets, so only a capture that carries the
// browser's cookies can fetch it.
func capSite(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "SECRET-COOKIE-4d1f", Path: "/"})
		io.WriteString(w, `<!doctype html><title>t</title><script>setTimeout(()=>{location.href="/dl?id=1"},500)</script>`)
	})
	// The name only comes from Content-Disposition (and the capture's name_hint), not from the url.
	mux.HandleFunc("/dl", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != secretCookie {
			http.Error(w, "no cookie", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="f.bin"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "f.bin", time.Time{}, bytes.NewReader(data))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// dupSite serves a page that waits at /barrier until two tabs have loaded it, then both
// start the same download at once, as two clicks on one link do.
func dupSite(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var mu sync.Mutex
	arrived := 0
	both := make(chan struct{})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "SECRET-COOKIE-4d1f", Path: "/"})
		io.WriteString(w, `<!doctype html><title>t</title><script>fetch("/barrier").then(()=>{location.href="/dl?id=1"})</script>`)
	})
	mux.HandleFunc("/barrier", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		arrived++
		if arrived == 2 {
			close(both)
		}
		mu.Unlock()
		select {
		case <-both:
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("/dl", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != secretCookie {
			http.Error(w, "no cookie", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="f.bin"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "f.bin", time.Time{}, bytes.NewReader(data))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// postSite submits a form (POST) whose answer is an attachment. Only a POST gets the file, as on
// sites that build a download from a form.
func postSite(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<!doctype html><title>t</title><form id=f method=post action="/dl"><input name=a value=1></form><script>setTimeout(()=>document.getElementById("f").submit(),500)</script>`)
	})
	mux.HandleFunc("/dl", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "post only", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="f.bin"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "f.bin", time.Time{}, bytes.NewReader(data))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// postRedirectSite submits a form (POST) to /go, which answers 303 See Other to /file. Only a
// POST reaches /go and only a GET gets the file, as on sites that hand the download to a redirect.
func postRedirectSite(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<!doctype html><title>t</title><form id=f method=post action="/go"><input name=a value=1></form><script>setTimeout(()=>document.getElementById("f").submit(),500)</script>`)
	})
	mux.HandleFunc("/go", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "post only", http.StatusMethodNotAllowed)
			return
		}
		http.Redirect(w, r, "/file", http.StatusSeeOther)
	})
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "get only", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="f.bin"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "f.bin", time.Time{}, bytes.NewReader(data))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func needBrowser(t *testing.T, bin string) string {
	t.Helper()
	if os.Getenv("E2E_BROWSER") != "1" {
		t.Skip("set E2E_BROWSER=1 to run a real browser")
	}
	p, err := exec.LookPath(bin)
	if err != nil {
		t.Skipf("%s is not installed", bin)
	}
	return p
}

// buildExt packs the extension with the dev key and returns the build dir.
func buildExt(t *testing.T) string {
	t.Helper()
	devKey(t) // skips without the dev key
	out := t.TempDir()
	c := exec.Command("go", "run", "./tools/extbuild", "-version", "0.2.0", "-out", out)
	c.Dir = ".."
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("extbuild: %v\n%s", err, b)
	}
	return out
}

// startProc runs a browser in its own process group and kills only that group.
func startProc(t *testing.T, env []string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		cmd.Wait()
	})
}

func nodeRun(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "node", append([]string{filepath.Join("..", "extension", "e2e", args[0])}, args[1:]...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("node %v: %v\n%s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

func dirEntries(dir string) []string {
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// chromRig is one Chromium-family browser on a throwaway profile with the
// extension installed the real way: through External Extensions.
type chromRig struct {
	t    *testing.T
	e    *env
	udd  string
	bdl  string // the browser's own download folder
	port string
}

// startChromium installs the extension with `browser install` and starts the
// browser headless. host is "ok", "none" (the host manifest is removed again)
// or "slow" (the host waits 20 s and then fails, so suggest() is held that long).
func startChromium(t *testing.T, e *env, binName, uddName, host string) *chromRig {
	t.Helper()
	bin := needBrowser(t, binName)
	crxFile := filepath.Join(buildExt(t), "lazyaria.crx")
	r := &chromRig{t: t, e: e, udd: filepath.Join(e.root, "cfg", uddName), bdl: filepath.Join(e.root, "browser-dl")}
	for _, d := range []string{filepath.Join(r.udd, "Default"), r.bdl} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	prefs, _ := json.Marshal(map[string]any{"download": map[string]any{"default_directory": r.bdl, "prompt_for_download": false}})
	if err := os.WriteFile(filepath.Join(r.udd, "Default", "Preferences"), prefs, 0o600); err != nil {
		t.Fatal(err)
	}
	bindir := t.TempDir()
	if err := os.Symlink(bin, filepath.Join(bindir, binName)); err != nil {
		t.Fatal(err)
	}
	e.vars[0] = "PATH=" + bindir + ":" + os.Getenv("PATH")
	id := strings.ToLower(uddName)
	if strings.Contains(id, "helium") {
		id = "helium"
	}
	e.ok("browser", "install", "--crx", crxFile, id)
	switch host {
	case "none":
		if err := os.Remove(filepath.Join(r.udd, "NativeMessagingHosts", browser.HostName+".json")); err != nil {
			t.Fatal(err)
		}
	case "slow":
		if err := os.WriteFile(filepath.Join(e.root, "data", "lazyaria", "nm-host"), []byte("#!/bin/sh\nsleep 20\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	startProc(t, e.vars, bin, "--user-data-dir="+r.udd, "--no-first-run", "--no-default-browser-check",
		"--password-store=basic", "--headless=new", "--remote-debugging-port=0", "about:blank")
	waitFor(t, 30*time.Second, "the debugging port", func() bool {
		b, err := os.ReadFile(filepath.Join(r.udd, "DevToolsActivePort"))
		if err != nil {
			return false
		}
		r.port = strings.Fields(string(b))[0]
		return true
	})
	// The extension's startup hello has stored the host's answer.
	waitFor(t, 45*time.Second, "the extension to say hello", func() bool {
		b, err := exec.Command("node", filepath.Join("..", "extension", "e2e", "chromium.mjs"), r.port, browser.ChromiumID(),
			"eval", `chrome.storage.local.get("hostState").then(v => v.hostState ? "yes" : "")`).Output()
		return err == nil && strings.Contains(string(b), "yes")
	})
	return r
}

func (r *chromRig) eval(js string) string {
	return nodeRun(r.t, "chromium.mjs", r.port, browser.ChromiumID(), "eval", js)
}

// sw runs js in the extension's service worker, where reading the badge does not clear it.
func (r *chromRig) sw(js string) string {
	return nodeRun(r.t, "chromium.mjs", r.port, browser.ChromiumID(), "sw", js)
}

func (r *chromRig) open(url string) {
	nodeRun(r.t, "chromium.mjs", r.port, browser.ChromiumID(), "open", url)
}

// wantCaptured: the job finishes with the right bytes, lazyaria keeps the
// file, and the browser's own folder stays empty.
func wantCaptured(t *testing.T, e *env, bdl string, data []byte, from string) {
	t.Helper()
	var j *store.Job
	waitFor(t, 45*time.Second, "the capture to finish", func() bool {
		for _, x := range e.jobs() {
			j = x
		}
		return j != nil && (j.State == store.Done || j.State == store.Error)
	})
	if j.State != store.Done {
		t.Fatalf("job ended %s (%s)", j.State, deref(j.ErrorMsg))
	}
	if j.Name != "f.bin" {
		t.Errorf("job name %q, want f.bin from the filename hint", j.Name)
	}
	checkFile(t, j, data)
	if j.CaptureFrom == nil || *j.CaptureFrom != from {
		t.Errorf("capture_from %q, want %q", deref(j.CaptureFrom), from)
	}
	time.Sleep(3 * time.Second)
	if got := dirEntries(bdl); len(got) != 0 {
		t.Errorf("the browser kept %v; want nothing", got)
	}
	if n := len(e.jobs()); n != 1 {
		t.Errorf("%d jobs, want 1", n)
	}
}

// wantBrowserTookIt: the browser finished the download itself and lazyaria
// has no job.
func wantBrowserTookIt(t *testing.T, e *env, bdl string, data []byte) {
	t.Helper()
	waitFor(t, 45*time.Second, "the browser to finish the download", func() bool {
		b, err := os.ReadFile(filepath.Join(bdl, "f.bin"))
		return err == nil && bytes.Equal(b, data)
	})
	time.Sleep(2 * time.Second)
	if n := len(e.jobs()); n != 0 {
		t.Errorf("lazyaria has %d jobs, want none", n)
	}
}

func browserCapture(t *testing.T, binName, uddName, from string) {
	t.Parallel()
	data := payload(512<<10, 0x71)
	srv := capSite(t, data)
	e := newEnv(t, fastPoll)
	e.ok("status") // start the daemon first, so it does not inherit the browser's pipes
	r := startChromium(t, e, binName, uddName, "ok")
	r.open(srv.URL + "/page")
	wantCaptured(t, e, r.bdl, data, from)
	// The capture counted on the toolbar icon. Read it in the worker: opening the popup clears it.
	if got := r.sw("chrome.action.getBadgeText({})"); got != `"1"` {
		t.Errorf("badge %s, want 1", got)
	}
	if n, err := strconv.Atoi(r.sw("chrome.notifications.getAll().then(o => Object.keys(o).length)")); err != nil || n < 1 {
		t.Errorf("no capture notification (%v)", err)
	}
	// The "Sent to lazyaria" notification stored its Undo action. This eval opens the popup.
	if got := r.eval(`chrome.storage.session.get(null).then(v => Object.entries(v).filter(([k]) => k.startsWith("n:")).map(([, x]) => x.actions.join()).join(";"))`); got != `"undo"` {
		t.Errorf("stored notification actions %s, want undo", got)
	}
	waitFor(t, 10*time.Second, "the badge to clear after the popup", func() bool {
		return r.sw("chrome.action.getBadgeText({})") == `""`
	})
}

func TestBrowserCaptureChromium(t *testing.T) { browserCapture(t, "chromium", "chromium", "chromium") }

func TestBrowserCaptureHelium(t *testing.T) {
	browserCapture(t, "helium-browser", "net.imput.helium", "chromium")
}

// A download started by a form submit stays in the browser and works there.
func TestBrowserCaptureFormPostStaysInBrowser(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x7a)
	srv := postSite(t, data)
	e := newEnv(t, fastPoll)
	e.ok("status")
	r := startChromium(t, e, "chromium", "chromium", "ok")
	r.open(srv.URL + "/page")
	wantBrowserTookIt(t, e, r.bdl, data)
	// A form submit is a miss: `!` on the icon and a notification saying the browser kept it.
	waitFor(t, 10*time.Second, "the left-in-browser badge", func() bool {
		return r.sw("chrome.action.getBadgeText({})") == `"!"`
	})
	waitFor(t, 10*time.Second, "the left-in-browser notification", func() bool {
		n, err := strconv.Atoi(r.sw("chrome.notifications.getAll().then(o => Object.keys(o).length)"))
		return err == nil && n >= 1
	})
	if got := r.eval(`chrome.storage.local.get("recent").then(v => v.recent[0].outcome + ":" + v.recent[0].why)`); got != `"left:post"` {
		t.Errorf("recent entry %s, want left:post", got)
	}
}

// A form submit that redirects to a GET file: lazyaria can fetch the final url, so it captures it.
func TestBrowserCaptureFormPostRedirectIsCaptured(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x7b)
	srv := postRedirectSite(t, data)
	e := newEnv(t, fastPoll)
	e.ok("status")
	r := startChromium(t, e, "chromium", "chromium", "ok")
	r.open(srv.URL + "/page")
	wantCaptured(t, e, r.bdl, data, "chromium")
}

// The same url from two tabs at once: lazyaria gets one job, the browser keeps nothing.
func TestBrowserCaptureDoubleClick(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x78)
	srv := dupSite(t, data)
	e := newEnv(t, fastPoll)
	e.ok("status")
	r := startChromium(t, e, "chromium", "chromium", "ok")
	r.open(srv.URL + "/page")
	r.open(srv.URL + "/page")
	wantCaptured(t, e, r.bdl, data, "chromium")
}

func TestBrowserCaptureHostMissingFallsBack(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x72)
	srv := capSite(t, data)
	e := newEnv(t, fastPoll)
	r := startChromium(t, e, "chromium", "chromium", "none")
	r.open(srv.URL + "/page")
	wantBrowserTookIt(t, e, r.bdl, data)
}

// capture.confirm = ask: the job waits paused, the popup shows its card, and
// Start in the popup lets it run.
func TestBrowserCaptureAskMode(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x76)
	srv := capSite(t, data)
	e := newEnv(t, fastPoll+"[capture]\nconfirm = \"ask\"\n")
	e.ok("status")
	r := startChromium(t, e, "chromium", "chromium", "ok")
	r.open(srv.URL + "/page")
	waitFor(t, 45*time.Second, "a job waiting for the user", func() bool {
		for _, x := range e.jobs() {
			if x.State == store.Paused {
				return true
			}
		}
		return false
	})
	waitFor(t, 20*time.Second, "the popup card's pending capture", func() bool {
		b, err := exec.Command("node", filepath.Join("..", "extension", "e2e", "chromium.mjs"), r.port, browser.ChromiumID(),
			"eval", `chrome.storage.session.get("pending").then(v => v.pending ? Object.values(v.pending)[0].name : "")`).Output()
		return err == nil && strings.TrimSpace(string(b)) == `"f.bin"`
	})
	// The popup page, as a user would see it: click Start once the card shows.
	r.eval(`new Promise(r => setTimeout(r, 1000)).then(() => { document.getElementById("start").click(); return new Promise(r => setTimeout(() => r("clicked"), 2000)); })`)
	wantCaptured(t, e, r.bdl, data, "chromium")
}

// A held suggest() must survive a slow host, and the browser must then
// finish the original request.
func TestBrowserCaptureSlowHostFallsBack(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x75)
	srv := capSite(t, data)
	e := newEnv(t, fastPoll)
	r := startChromium(t, e, "chromium", "chromium", "slow")
	r.open(srv.URL + "/page")
	wantBrowserTookIt(t, e, r.bdl, data)
}

func TestBrowserCaptureSiteOff(t *testing.T) {
	for name, js := range map[string]string{
		"never-site":   `chrome.storage.local.set({neverSites: ["127.0.0.1"]}).then(() => "set")`,
		"switched-off": `chrome.storage.local.set({enabled: false}).then(() => "set")`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := payload(512<<10, 0x73)
			srv := capSite(t, data)
			e := newEnv(t, fastPoll)
			e.ok("status")
			r := startChromium(t, e, "chromium", "chromium", "ok")
			if got := r.eval(js); got != `"set"` {
				t.Fatalf("storage.set said %s", got)
			}
			r.open(srv.URL + "/page")
			wantBrowserTookIt(t, e, r.bdl, data)
		})
	}
}

// geckoRig starts a Firefox-family browser headless on a throwaway profile
// and installs the extension as a temporary add-on over WebDriver BiDi
// when the returned open func runs (Firefox allows one BiDi session).
func geckoRig(t *testing.T, binName string, withHost bool) (e *env, bdl string, open func(url string)) {
	t.Helper()
	bin := needBrowser(t, binName)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dist := buildExt(t)
	e = newEnv(t, fastPoll)
	e.ok("status")
	bdl = filepath.Join(e.root, "browser-dl")
	profile := filepath.Join(e.root, "ffprofile")
	for _, d := range []string{bdl, profile, filepath.Join(e.root, ".mozilla", "firefox"), filepath.Join(e.root, ".zen")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	userJS := fmt.Sprintf(`user_pref("browser.download.folderList", 2);
user_pref("browser.download.dir", %q);
user_pref("browser.download.useDownloadDir", true);
user_pref("browser.download.always_ask_before_handling_new_types", false);
user_pref("browser.shell.checkDefaultBrowser", false);
user_pref("datareporting.policy.dataSubmissionEnabled", false);
user_pref("browser.startup.homepage_override.mstone", "ignore");
`, bdl)
	if err := os.WriteFile(filepath.Join(profile, "user.js"), []byte(userJS), 0o600); err != nil {
		t.Fatal(err)
	}
	bindir := t.TempDir()
	// install opens the add-on page in the browser it finds; give it a stub
	// that does nothing, then put the real binary in its place.
	if err := os.WriteFile(filepath.Join(bindir, binName), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.vars[0] = "PATH=" + bindir + ":" + os.Getenv("PATH")
	e.run("browser", "install", map[string]string{"firefox": "firefox", "zen-browser": "zen"}[binName]) // the host manifest; the add-on page opens in the stub
	if err := os.Remove(filepath.Join(bindir, binName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, filepath.Join(bindir, binName)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.root, ".mozilla", "native-messaging-hosts", browser.HostName+".json")); err != nil {
		t.Fatalf("no host manifest: %v", err)
	}
	if !withHost {
		os.Remove(filepath.Join(e.root, ".mozilla", "native-messaging-hosts", browser.HostName+".json"))
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	startProc(t, e.vars, bin, "--headless", "--no-remote", "--remote-debugging-port="+port, "--profile", profile, "about:blank")
	waitFor(t, 45*time.Second, "the BiDi port", func() bool {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second)
		if err == nil {
			c.Close()
		}
		return err == nil
	})
	return e, bdl, func(url string) { nodeRun(t, "firefox.mjs", port, filepath.Join(dist, "firefox"), url) }
}

func geckoCapture(t *testing.T, binName string) {
	t.Parallel()
	data := payload(512<<10, 0x74)
	srv := capSite(t, data)
	e, bdl, open := geckoRig(t, binName, true)
	open(srv.URL + "/page")
	wantCaptured(t, e, bdl, data, "firefox")
}

func TestBrowserCaptureFirefox(t *testing.T) { geckoCapture(t, "firefox") }
func TestBrowserCaptureZen(t *testing.T)     { geckoCapture(t, "zen-browser") }

// Firefox pauses the download first; with no host it must resume and finish.
func TestBrowserCaptureFirefoxHostMissingFallsBack(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x77)
	srv := capSite(t, data)
	e, bdl, open := geckoRig(t, "firefox", false)
	open(srv.URL + "/page")
	wantBrowserTookIt(t, e, bdl, data)
}
