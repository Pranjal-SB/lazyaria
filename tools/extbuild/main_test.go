package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

func writeKey(t *testing.T, k *rsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "k.pem")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func runBuild(t *testing.T, extra ...string) (out string, code int, errOut string) {
	t.Helper()
	out = t.TempDir()
	// No key given and none in the environment: the CRX is skipped.
	t.Setenv("LAZYARIA_CRX_KEY", "")
	t.Setenv("HOME", t.TempDir())
	var so, se bytes.Buffer
	args := append([]string{"-src", "../../extension", "-version", "0.2.0", "-out", out}, extra...)
	code = run(args, &so, &se)
	return out, code, se.String()
}

func readManifest(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestManifestChromium(t *testing.T) {
	out, code, e := runBuild(t)
	if code != 0 {
		t.Fatal(e)
	}
	m := readManifest(t, filepath.Join(out, "chromium", "manifest.json"))
	if m["key"] != browser.ChromiumKey || m["version"] != "0.2.0" || m["minimum_chrome_version"] != "127" {
		t.Errorf("manifest %v", m)
	}
	if _, ok := m["browser_specific_settings"]; ok {
		t.Error("chromium manifest has browser_specific_settings")
	}
	bg := m["background"].(map[string]any)
	if bg["service_worker"] != "background.js" || bg["type"] != "module" || bg["scripts"] != nil {
		t.Errorf("background %v", bg)
	}
	if _, err := os.Stat(filepath.Join(out, "chromium", "names.js")); err != nil {
		t.Error(err)
	}
}

func TestManifestFirefox(t *testing.T) {
	out, code, e := runBuild(t)
	if code != 0 {
		t.Fatal(e)
	}
	m := readManifest(t, filepath.Join(out, "firefox", "manifest.json"))
	if _, ok := m["key"]; ok {
		t.Error("firefox manifest has a key")
	}
	g := m["browser_specific_settings"].(map[string]any)["gecko"].(map[string]any)
	if g["id"] != browser.GeckoID || g["strict_min_version"] != "128.0" {
		t.Errorf("gecko %v", g)
	}
	dc, _ := g["data_collection_permissions"].(map[string]any)
	if req, _ := dc["required"].([]any); len(req) != 1 || req[0] != "none" {
		t.Errorf("data_collection_permissions %v", g["data_collection_permissions"])
	}
	bg := m["background"].(map[string]any)
	if s, _ := bg["scripts"].([]any); len(s) != 1 || s[0] != "background.js" || bg["service_worker"] != nil || bg["type"] != "module" {
		t.Errorf("background %v", bg)
	}
}

func TestBuildDeterministic(t *testing.T) {
	a, _, _ := runBuild(t)
	b, _, _ := runBuild(t)
	x, _ := os.ReadFile(filepath.Join(a, "lazyaria.xpi"))
	y, _ := os.ReadFile(filepath.Join(b, "lazyaria.xpi"))
	if len(x) == 0 || !bytes.Equal(x, y) {
		t.Error("two builds differ")
	}
	zr, err := zip.NewReader(bytes.NewReader(x), int64(len(x)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if !strings.Contains(strings.Join(names, " "), "manifest.json") {
		t.Errorf("xpi entries %v", names)
	}
}

func TestKeyMismatchRefused(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	_, code, e := runBuild(t, "-key", writeKey(t, k))
	if code == 0 || !strings.Contains(e, "does not match ChromiumKey") {
		t.Errorf("exit %d, stderr %q", code, e)
	}
}

func TestBadVersionRefused(t *testing.T) {
	var so, se bytes.Buffer
	if code := run([]string{"-src", "../../extension", "-version", "v0.2", "-out", t.TempDir()}, &so, &se); code == 0 {
		t.Error("accepted a bad version")
	}
}

// Needs the dev key; the key itself is never in the repository.
func TestCRXVerifies(t *testing.T) {
	home, _ := os.UserHomeDir()
	key := filepath.Join(home, ".local", "share", "lazyaria-dev", "crx-key.pem")
	if _, err := os.Stat(key); err != nil {
		t.Skip("no dev CRX key")
	}
	out, code, e := runBuild(t, "-key", key)
	if code != 0 {
		t.Fatal(e)
	}
	b, err := os.ReadFile(filepath.Join(out, "lazyaria.crx"))
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := crx.Parse(b)
	if err != nil || id != browser.ChromiumID() {
		t.Fatalf("id %q, err %v; want %q", id, err, browser.ChromiumID())
	}
}

func TestOutKeepsUnrelatedFiles(t *testing.T) {
	out := t.TempDir()
	keep := filepath.Join(out, "notes.txt")
	os.WriteFile(keep, []byte("mine"), 0o644)
	os.MkdirAll(filepath.Join(out, "chromium"), 0o755)
	os.WriteFile(filepath.Join(out, "chromium", "stale.js"), nil, 0o644)
	t.Setenv("LAZYARIA_CRX_KEY", "")
	t.Setenv("HOME", t.TempDir())
	var so, se bytes.Buffer
	if code := run([]string{"-src", "../../extension", "-version", "0.2.0", "-out", out}, &so, &se); code != 0 {
		t.Fatal(se.String())
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "mine" {
		t.Errorf("unrelated file lost: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "chromium", "stale.js")); err == nil {
		t.Error("stale build file kept")
	}
}

func TestReadTreeSkipsJunk(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "a.js"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(d, ".a.js.swp"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(d, "a.js~"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(d, "#a.js#"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(d, ".git"), 0o755)
	os.WriteFile(filepath.Join(d, ".git", "HEAD"), []byte("x"), 0o644)
	secret := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(secret, []byte("s"), 0o644)
	if err := os.Symlink(secret, filepath.Join(d, "link.js")); err != nil {
		t.Skip("no symlinks")
	}
	got, err := readTree(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || string(got["a.js"]) != "a" {
		t.Errorf("readTree kept %v", got)
	}
}
