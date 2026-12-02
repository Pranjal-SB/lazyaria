package browser

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

// testCRX builds a CRX of the given version signed with key.
func testCRX(t *testing.T, key *rsa.PrivateKey, version string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create("manifest.json")
	f.Write([]byte(`{"version":"` + version + `"}`))
	w.Close()
	out, err := crx.Pack(b.Bytes(), key)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// useTestKey makes a throwaway key the one CRXs must be signed with.
func useTestKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	old := ExpectedID
	ExpectedID = func() string { return crx.IDFromKey(der) }
	t.Cleanup(func() { ExpectedID = old })
	return key
}

func writeCRX(t *testing.T, path string, key *rsa.PrivateKey, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, testCRX(t, key, version), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeExe is a script that prints its arguments.
func fakeExe(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "lazyaria")
	mustWrite(t, p, "#!/bin/sh\necho \"$@\"\n")
	os.Chmod(p, 0o755)
	return p
}

func readJSON(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func chromiumEnv(t *testing.T) (Env, Browser) {
	e := testEnv(t, "chromium", "firefox")
	mustWrite(t, filepath.Join(e.configHome(), "chromium", "Default", "Preferences"), "{}")
	return e, mustB(t, "chromium")
}

func TestInstallChromiumWritesFiles(t *testing.T) {
	key := useTestKey(t)
	e, b := chromiumEnv(t)
	crxFile := filepath.Join(t.TempDir(), "x.crx")
	writeCRX(t, crxFile, key, "0.2.0")
	exe := fakeExe(t, t.TempDir())
	st, err := Install(context.Background(), e, InstallOptions{Exe: exe, Version: "0.2.0", CRX: crxFile}, "chromium")
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 1 || st[0].State != Restart {
		t.Fatalf("status = %+v", st)
	}
	m := readJSON(t, e.HostManifestPath(b))
	if m["name"] != HostName || m["path"] != filepath.Join(DataDir(e), "nm-host") || m["type"] != "stdio" {
		t.Errorf("manifest = %v", m)
	}
	if o := m["allowed_origins"].([]any); len(o) != 1 || o[0] != "chrome-extension://"+ChromiumID()+"/" {
		t.Errorf("allowed_origins = %v", o)
	}
	x := readJSON(t, e.externalPath(b))
	if x["external_crx"] != filepath.Join(DataDir(e), "lazyaria.crx") || x["external_version"] != "0.2.0" {
		t.Errorf("external = %v", x)
	}
	if got, _ := os.ReadFile(CRXPath(e)); !bytes.Equal(got, testCRXBytes(t, crxFile)) {
		t.Error("lazyaria.crx is not the given CRX")
	}
	out, err := exec.Command(WrapperPath(e), "a", "b").Output()
	if err != nil || strings.TrimSpace(string(out)) != "nm-host a b" {
		t.Errorf("wrapper printed %q, %v", out, err)
	}
	if st, _ := os.Stat(WrapperPath(e)); st.Mode().Perm() != 0o755 {
		t.Errorf("wrapper mode %v", st.Mode())
	}
}

func testCRXBytes(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWrapperQuotesPath(t *testing.T) {
	key := useTestKey(t)
	e, _ := chromiumEnv(t)
	crxFile := filepath.Join(t.TempDir(), "x.crx")
	writeCRX(t, crxFile, key, "0.2.0")
	exe := fakeExe(t, filepath.Join(t.TempDir(), "it's dir"))
	if _, err := Install(context.Background(), e, InstallOptions{Exe: exe, Version: "0.2.0", CRX: crxFile}, "chromium"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(WrapperPath(e), "x").Output()
	if err != nil || strings.TrimSpace(string(out)) != "nm-host x" {
		t.Fatalf("wrapper printed %q, %v", out, err)
	}
}

func TestInstallLeavesOthers(t *testing.T) {
	key := useTestKey(t)
	e, b := chromiumEnv(t)
	other := filepath.Join(e.UserDataDir(b), "NativeMessagingHosts", "other.json")
	flags := filepath.Join(e.configHome(), "chromium-flags.conf")
	mustWrite(t, other, `{"name":"other"}`)
	mustWrite(t, flags, "--load-extension=/x\n")
	crxFile := filepath.Join(t.TempDir(), "x.crx")
	writeCRX(t, crxFile, key, "0.2.0")
	o := InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "0.2.0", CRX: crxFile}
	if _, err := Install(context.Background(), e, o); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{other: `{"name":"other"}`, flags: "--load-extension=/x\n"} {
		if got, _ := os.ReadFile(p); string(got) != want {
			t.Errorf("%s changed: %q", p, got)
		}
	}
}

func TestInstallFirefoxHostOnly(t *testing.T) {
	e := testEnv(t, "firefox")
	mustWrite(t, filepath.Join(e.home(), ".mozilla", "firefox", "profiles.ini"), "")
	started := 0
	old := startBrowser
	startBrowser = func(string, ...string) error { started++; return nil }
	t.Cleanup(func() { startBrowser = old })
	st, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "dev"}, "firefox")
	if err != nil {
		t.Fatal(err)
	}
	m := readJSON(t, e.HostManifestPath(mustB(t, "firefox")))
	if a := m["allowed_extensions"].([]any); len(a) != 1 || a[0] != GeckoID {
		t.Errorf("allowed_extensions = %v", a)
	}
	if started != 1 {
		t.Errorf("browser started %d times, want 1 (the add-on page)", started)
	}
	if len(st) != 1 || st[0].State != AddonPending {
		t.Errorf("status = %+v", st)
	}
	if _, err := os.Stat(CRXPath(e)); err == nil {
		t.Error("Firefox install wrote a CRX")
	}
}

func TestFindCRXOrder(t *testing.T) {
	key := useTestKey(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	e := testEnv(t)
	binDir := t.TempDir()
	exe := fakeExe(t, binDir)
	o := InstallOptions{Exe: exe, Version: "0.2.0"}
	cache := filepath.Join(DataDir(e), "lazyaria-0.2.0.crx")
	writeCRX(t, cache, key, "0.2.0")
	beside := filepath.Join(binDir, "lazyaria.crx")

	writeCRX(t, beside, key, "0.1.0") // wrong version: skipped
	if got, err := FindCRX(context.Background(), e, o); err != nil || got != cache {
		t.Fatalf("wrong-version candidate: got %q, %v", got, err)
	}
	writeCRX(t, beside, other, "0.2.0") // another key: skipped
	if got, err := FindCRX(context.Background(), e, o); err != nil || got != cache {
		t.Fatalf("foreign-key candidate: got %q, %v", got, err)
	}
	writeCRX(t, beside, key, "0.2.0")
	if got, err := FindCRX(context.Background(), e, o); err != nil || got != beside {
		t.Fatalf("step 2 should win: got %q, %v", got, err)
	}
	// --crx beats everything, and a bad one is an error, not a fallthrough.
	bad := filepath.Join(t.TempDir(), "bad.crx")
	mustWrite(t, bad, "nope")
	o.CRX = bad
	if _, err := FindCRX(context.Background(), e, o); err == nil {
		t.Error("a bad --crx fell through")
	}
}

func TestFindCRXFetchCaches(t *testing.T) {
	key := useTestKey(t)
	e := testEnv(t)
	calls := 0
	o := InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "0.2.0", Fetch: func(context.Context, string) ([]byte, error) {
		calls++
		return testCRX(t, key, "0.2.0"), nil
	}}
	got, err := FindCRX(context.Background(), e, o)
	if err != nil || got != filepath.Join(DataDir(e), "lazyaria-0.2.0.crx") {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := FindCRX(context.Background(), e, o); err != nil || calls != 1 {
		t.Fatalf("second find: calls=%d err=%v", calls, err)
	}
}

func TestFindCRXDevBuild(t *testing.T) {
	_, err := FindCRX(context.Background(), testEnv(t), InstallOptions{Exe: "x", Version: "dev"})
	if err == nil || !strings.Contains(err.Error(), "development build") || !strings.Contains(err.Error(), "--crx") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallNoCRXLeavesChromiumUntouched(t *testing.T) {
	e, b := chromiumEnv(t)
	st, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "dev"}, "chromium")
	if err != nil {
		t.Fatal(err)
	}
	if st[0].State != Broken || !strings.Contains(st[0].Detail, "development build") {
		t.Fatalf("status = %+v", st[0])
	}
	if _, err := os.Stat(e.HostManifestPath(b)); err == nil {
		t.Error("a host manifest was written without a CRX")
	}
	if _, err := os.Stat(WrapperPath(e)); err == nil {
		t.Error("a host wrapper was written without a CRX")
	}
}

func listFiles(t *testing.T, root string) []string {
	var out []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func TestUninstallOnlyOurs(t *testing.T) {
	key := useTestKey(t)
	e, b := chromiumEnv(t)
	mustWrite(t, filepath.Join(e.home(), ".mozilla", "firefox", "profiles.ini"), "")
	other := filepath.Join(e.UserDataDir(b), "NativeMessagingHosts", "other.json")
	otherExt := filepath.Join(e.UserDataDir(b), "External Extensions", "zzz.json")
	mustWrite(t, other, `{"name":"other"}`)
	mustWrite(t, otherExt, `{"external_crx":"/elsewhere/x.crx"}`)
	before := listFiles(t, e.home())
	crxFile := filepath.Join(t.TempDir(), "x.crx")
	writeCRX(t, crxFile, key, "0.2.0")
	if _, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "0.2.0", CRX: crxFile}); err != nil {
		t.Fatal(err)
	}
	// Removing one browser keeps the shared files for the other.
	if _, err := Uninstall(e, nil, "chromium"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(WrapperPath(e)); err != nil {
		t.Error("the wrapper went while Firefox is still connected")
	}
	if _, err := Uninstall(e, nil); err != nil {
		t.Fatal(err)
	}
	if after := listFiles(t, e.home()); !slices.Equal(before, after) {
		t.Errorf("files differ.\nbefore %v\nafter  %v", before, after)
	}
	for _, p := range []string{other, otherExt} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed", p)
		}
	}
}

func TestInstallUnknownID(t *testing.T) {
	_, err := Install(context.Background(), testEnv(t), InstallOptions{Exe: "x"}, "netscape")
	if err == nil || !strings.Contains(err.Error(), "chromium") || !strings.Contains(err.Error(), "netscape") {
		t.Fatalf("err = %v", err)
	}
}
