package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/buildinfo"
)

func TestParseTag(t *testing.T) {
	for tag, want := range map[string]string{"v0.2.0": "0.2.0", "1.10.3": "1.10.3", "v1.0.0-rc1": "", "latest": "", "v1.2": "", "v1.2.3/../x": ""} {
		got, err := parseTag(tag)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("parseTag(%q) = %q, %v; want %q", tag, got, err, want)
		}
	}
}

// release is a fake release server: /latest redirects to the tag, and
// /download/v<ver>/ serves the asset and checksums.txt.
type release struct {
	srv      *httptest.Server
	version  string
	asset    []byte
	sums     string
	noTag    bool              // /latest answers without a redirect
	files    map[string][]byte // extra assets served beside the archive
	requests []*http.Request
}

func newRelease(t *testing.T, version, script string) *release {
	t.Helper()
	r := &release{version: version, asset: tarball(t, script)}
	r.sums = fmt.Sprintf("%x  %s\n", sha256.Sum256(r.asset), Asset())
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.requests = append(r.requests, req)
		dl := "/download/v" + r.version + "/"
		switch req.URL.Path {
		case "/latest":
			if r.noTag {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			http.Redirect(w, req, "/releases/tag/v"+r.version, http.StatusFound)
		case "/api/latest":
			fmt.Fprintf(w, `{"tag_name": "v%s"}`, r.version)
		case "/api/tags/v" + r.version:
			fmt.Fprint(w, `{"body": "- faster"}`)
		case dl + "checksums.txt":
			fmt.Fprint(w, r.sums)
		case dl + Asset():
			w.Write(r.asset)
		default:
			if b, ok := r.files[strings.TrimPrefix(req.URL.Path, dl)]; ok && strings.HasPrefix(req.URL.Path, dl) {
				w.Write(b)
				return
			}
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *release) client() *Client {
	return &Client{HTTP: r.srv.Client(), Base: r.srv.URL, API: r.srv.URL + "/api"}
}

func tarball(t *testing.T, script string) []byte {
	return tarballOf(t, map[string]string{"README.md": "readme", "lazyaria": script})
}

func tarballOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	zw.Close()
	return b.Bytes()
}

// versionScript is a stand-in binary whose `version` prints v.
func versionScript(v string) string {
	return fmt.Sprintf("#!/bin/sh\necho 'lazyaria %s (protocol 1)'\n", v)
}

func TestLatestRedirect(t *testing.T) {
	r := newRelease(t, "0.2.0", "")
	got, err := r.client().Latest(context.Background())
	if err != nil || got != "0.2.0" {
		t.Fatalf("Latest = %q, %v", got, err)
	}
	if len(r.requests) != 1 {
		t.Fatalf("%d requests, want 1 (no redirect followed)", len(r.requests))
	}
	req := r.requests[0]
	if req.Method != http.MethodHead || req.Header.Get("User-Agent") != "lazyaria/"+buildinfo.Version {
		t.Errorf("request %s with User-Agent %q", req.Method, req.Header.Get("User-Agent"))
	}
	for k := range req.Header {
		if k != "User-Agent" && k != "Accept-Encoding" {
			t.Errorf("unexpected header %s sent", k)
		}
	}
}

func TestLatestFallsBackToAPI(t *testing.T) {
	r := newRelease(t, "0.3.1", "")
	r.noTag = true
	if got, err := r.client().Latest(context.Background()); err != nil || got != "0.3.1" {
		t.Fatalf("Latest = %q, %v", got, err)
	}
	c := r.client()
	c.API = ""
	if _, err := c.Latest(context.Background()); err == nil {
		t.Fatal("no error without the redirect and without the API")
	}
	if n, err := r.client().Notes(context.Background(), "0.3.1"); err != nil || n != "- faster" {
		t.Fatalf("Notes = %q, %v", n, err)
	}
}

func installed(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("self-update does not run on Windows")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir()) // the CRX cache must not reach the real one
	exe := filepath.Join(t.TempDir(), "lazyaria")
	if err := os.WriteFile(exe, []byte(versionScript("0.1.0")), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestInstall(t *testing.T) {
	exe := installed(t)
	r := newRelease(t, "0.2.0", versionScript("0.2.0"))
	if err := r.client().Install(context.Background(), "0.2.0", exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != versionScript("0.2.0") {
		t.Errorf("exe is %q", b)
	}
	if b, _ := os.ReadFile(OldPath(exe)); string(b) != versionScript("0.1.0") {
		t.Errorf("old is %q", b)
	}
	if ents, _ := os.ReadDir(filepath.Dir(exe)); len(ents) != 2 {
		t.Errorf("temp files left behind: %v", ents)
	}
}

func TestInstallRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(t *testing.T, r *release)
		want   string
	}{
		"mismatch":     {func(_ *testing.T, r *release) { r.sums = strings.Repeat("0", 64) + "  " + Asset() + "\n" }, "checksum mismatch"},
		"not listed":   {func(_ *testing.T, r *release) { r.sums = "" }, "not listed"},
		"wrong binary": {func(t *testing.T, r *release) { r.asset = tarball(t, versionScript("0.3.0")); r.sums = sumsOf(r.asset) }, "not version 0.2.0"},
		"no binary":    {func(_ *testing.T, r *release) { r.asset = []byte("not gzip"); r.sums = sumsOf(r.asset) }, "unpack"},
	} {
		t.Run(name, func(t *testing.T) {
			exe := installed(t)
			r := newRelease(t, "0.2.0", versionScript("0.2.0"))
			tc.mutate(t, r)
			err := r.client().Install(context.Background(), "0.2.0", exe)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if b, _ := os.ReadFile(exe); string(b) != versionScript("0.1.0") {
				t.Errorf("exe changed to %q", b)
			}
			if ents, _ := os.ReadDir(filepath.Dir(exe)); len(ents) != 1 {
				t.Errorf("files left behind: %v", ents)
			}
		})
	}
}

func sumsOf(b []byte) string { return fmt.Sprintf("%x  %s\n", sha256.Sum256(b), Asset()) }

func TestEligible(t *testing.T) {
	exe := installed(t)
	dir := t.TempDir()
	receipt := filepath.Join(dir, "install.json")
	write := func(s string) { os.WriteFile(receipt, []byte(s), 0o644) }
	link := filepath.Join(filepath.Dir(exe), "laria")
	os.Symlink("lazyaria", link)

	if why := Eligible("release", exe, receipt); !strings.Contains(why, "install script") {
		t.Errorf("no receipt: %q", why)
	}
	write(fmt.Sprintf(`{"source": "script", "path": %q, "version": "0.1.0"}`, exe))
	if why := Eligible("release", exe, receipt); why != "" {
		t.Errorf("script install: %q", why)
	}
	if why := Eligible("release", link, receipt); why != "" {
		t.Errorf("through the laria link: %q", why)
	}
	if why := Eligible("", exe, receipt); why == "" {
		t.Error("a source build may replace itself")
	}
	if why := Eligible("release", filepath.Join(dir, "lazyaria"), receipt); why == "" {
		t.Error("a binary elsewhere may replace itself")
	}
	write(fmt.Sprintf(`{"source": "brew", "path": %q}`, exe))
	if why := Eligible("release", exe, receipt); why == "" {
		t.Error("a receipt from something else counts")
	}
	if os.Getuid() != 0 {
		write(fmt.Sprintf(`{"source": "script", "path": %q}`, exe))
		os.Chmod(filepath.Dir(exe), 0o500)
		defer os.Chmod(filepath.Dir(exe), 0o700)
		if why := Eligible("release", exe, receipt); !strings.Contains(why, "not writable") {
			t.Errorf("read-only folder: %q", why)
		}
	}
}

func TestHint(t *testing.T) {
	for _, tc := range []struct{ source, exe, want string }{
		{"release", "/opt/homebrew/bin/lazyaria", "brew upgrade lazyaria"},
		{"release", "/home/linuxbrew/.linuxbrew/Caskroom/lazyaria/0.1.0/lazyaria", "brew upgrade lazyaria"},
		{"aur", "/usr/bin/lazyaria", "AUR helper"},
		{"", "/home/me/go/bin/lazyaria", "go install"},
		{"release", "/home/me/bin/lazyaria", "install.sh | sh"},
	} {
		if got := Hint(tc.source, tc.exe); !strings.Contains(got, tc.want) {
			t.Errorf("Hint(%q, %q) = %q, want %q", tc.source, tc.exe, got, tc.want)
		}
	}
}

func TestReceiptPath(t *testing.T) {
	env := map[string]string{"HOME": "/home/me"}
	if got := ReceiptPath(func(k string) string { return env[k] }); got != "/home/me/.local/share/lazyaria/install.json" {
		t.Errorf("got %s", got)
	}
	env["XDG_DATA_HOME"] = "/data"
	if got := ReceiptPath(func(k string) string { return env[k] }); got != "/data/lazyaria/install.json" {
		t.Errorf("got %s", got)
	}
}

func TestFetchAssetChecksum(t *testing.T) {
	r := newRelease(t, "0.2.0", versionScript("0.2.0"))
	r.files = map[string][]byte{"lazyaria.crx": []byte("crx-bytes")}
	r.sums += fmt.Sprintf("%x  lazyaria.crx\n", sha256.Sum256(r.files["lazyaria.crx"]))
	ctx := context.Background()
	got, err := r.client().FetchAsset(ctx, "0.2.0", "lazyaria.crx", 1<<20)
	if err != nil || string(got) != "crx-bytes" {
		t.Fatalf("got %q, %v", got, err)
	}
	r.files["lazyaria.crx"] = []byte("tampered")
	if _, err := r.client().FetchAsset(ctx, "0.2.0", "lazyaria.crx", 1<<20); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("tampered asset: %v", err)
	}
	if _, err := r.client().FetchAsset(ctx, "0.2.0", "other.bin", 1<<20); err == nil || !strings.Contains(err.Error(), "not listed") {
		t.Errorf("unlisted asset: %v", err)
	}
}

// connectBrowser fakes a connected browser: the wrapper `laria browser
// install` writes (the same name browser.WrapperPath uses).
func connectBrowser(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(DataDir(os.Getenv), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(DataDir(os.Getenv), "nm-host"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestInstallCachesCRX(t *testing.T) {
	exe := installed(t)
	connectBrowser(t)
	old := CRXCachePath(os.Getenv, "0.1.0")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newRelease(t, "0.2.0", "")
	r.asset = tarballOf(t, map[string]string{"lazyaria": versionScript("0.2.0"), "lazyaria.crx": "crx-bytes"})
	r.sums = sumsOf(r.asset)
	if err := r.client().Install(context.Background(), "0.2.0", exe); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(CRXCachePath(os.Getenv, "0.2.0")); err != nil || string(b) != "crx-bytes" {
		t.Fatalf("cache = %q, %v", b, err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the older version's CRX was kept")
	}
}

func TestInstallNoBrowserNoCRXCache(t *testing.T) {
	exe := installed(t)
	r := newRelease(t, "0.2.0", "")
	r.asset = tarballOf(t, map[string]string{"lazyaria": versionScript("0.2.0"), "lazyaria.crx": "crx-bytes"})
	r.sums = sumsOf(r.asset)
	if err := r.client().Install(context.Background(), "0.2.0", exe); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CRXCachePath(os.Getenv, "0.2.0")); err == nil {
		t.Error("a CRX was cached with no browser connected")
	}
}

func TestInstallWithoutCRX(t *testing.T) {
	exe := installed(t)
	r := newRelease(t, "0.2.0", versionScript("0.2.0"))
	if err := r.client().Install(context.Background(), "0.2.0", exe); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CRXCachePath(os.Getenv, "0.2.0")); err == nil {
		t.Error("a CRX appeared from nowhere")
	}
}
