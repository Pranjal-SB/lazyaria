// Command extbuild builds the browser extension packages from extension/.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

var versionRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("extbuild", flag.ContinueOnError)
	fl.SetOutput(stderr)
	version := fl.String("version", "", "extension version, N.N.N")
	keyFile := fl.String("key", "", "CRX signing key (PEM); default $LAZYARIA_CRX_KEY, else the dev key")
	out := fl.String("out", "extension/dist", "output directory")
	src := fl.String("src", "extension", "extension source directory")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if err := build(*src, *out, *version, *keyFile, stdout); err != nil {
		fmt.Fprintln(stderr, "extbuild:", err)
		return 1
	}
	return 0
}

type files map[string][]byte

func build(src, out, version, keyFile string, stdout io.Writer) error {
	if !versionRE.MatchString(version) {
		return fmt.Errorf("version %q is not N.N.N", version)
	}
	key, err := loadKey(keyFile, stdout)
	if err != nil {
		return err
	}
	base, err := os.ReadFile(filepath.Join(src, "manifest.json"))
	if err != nil {
		return err
	}
	assets, err := readTree(filepath.Join(src, "src"))
	if err != nil {
		return err
	}
	// Only what a build writes: -out may be a directory that holds other things.
	for _, n := range []string{"chromium", "firefox", "lazyaria.crx", "lazyaria.xpi"} {
		if err := os.RemoveAll(filepath.Join(out, n)); err != nil {
			return err
		}
	}
	var chromeZip []byte
	for _, target := range []string{"chromium", "firefox"} {
		m, err := manifest(base, target, version)
		if err != nil {
			return err
		}
		ff := files{"manifest.json": m}
		for k, v := range assets {
			ff[k] = v
		}
		dir := filepath.Join(out, target)
		for name, b := range ff {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, b, 0o644); err != nil {
				return err
			}
		}
		z, err := zipFiles(ff)
		if err != nil {
			return err
		}
		if target == "chromium" {
			chromeZip = z
			continue
		}
		if err := os.WriteFile(filepath.Join(out, "lazyaria.xpi"), z, 0o644); err != nil {
			return err
		}
	}
	if key == nil {
		return nil
	}
	c, err := crx.Pack(chromeZip, key)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "lazyaria.crx"), c, 0o644)
}

// manifest turns the base manifest into the one for a browser family.
func manifest(base []byte, target, version string) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	m["version"] = version
	switch target {
	case "chromium":
		m["key"] = browser.ChromiumKey
		m["minimum_chrome_version"] = "127"
		m["background"] = map[string]any{"service_worker": "background.js", "type": "module"}
	case "firefox":
		m["background"] = map[string]any{"scripts": []string{"background.js"}, "type": "module"}
		m["browser_specific_settings"] = map[string]any{"gecko": map[string]any{"id": browser.GeckoID, "strict_min_version": "128.0", "data_collection_permissions": map[string]any{"required": []string{"none"}}}}
	}
	return json.MarshalIndent(m, "", "  ")
}

func readTree(root string) (files, error) {
	fsys := os.DirFS(root)
	res := files{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Dotfiles, editor backups and swap files stay out; so does anything
		// that is not a regular file (a symlink is never followed).
		n := d.Name()
		if p != "." && (strings.HasPrefix(n, ".") || strings.HasPrefix(n, "#") || strings.HasSuffix(n, "~")) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		res[p] = b
		return err
	})
	return res, err
}

// zipFiles writes sorted entries with a fixed time, so builds repeat byte for byte.
func zipFiles(in files) ([]byte, error) {
	names := make([]string, 0, len(in))
	for n := range in {
		names = append(names, n)
	}
	slices.Sort(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(in[n]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// loadKey returns nil, with a note, when no key was asked for and none is at
// the default places.
func loadKey(keyFile string, stdout io.Writer) (*rsa.PrivateKey, error) {
	explicit := keyFile != ""
	if !explicit {
		keyFile = os.Getenv("LAZYARIA_CRX_KEY")
		explicit = keyFile != ""
	}
	if !explicit {
		home, _ := os.UserHomeDir()
		keyFile = filepath.Join(home, ".local", "share", "lazyaria-dev", "crx-key.pem")
	}
	b, err := os.ReadFile(keyFile)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		fmt.Fprintln(stdout, "extbuild: no CRX key found; skipping lazyaria.crx")
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, fmt.Errorf("%s is not a PEM file", keyFile)
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		rk, err2 := x509.ParsePKCS1PrivateKey(blk.Bytes)
		if err2 != nil {
			return nil, fmt.Errorf("%s: %w", keyFile, err)
		}
		k = rk
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s is not an RSA key", keyFile)
	}
	pub, err := x509.MarshalPKIXPublicKey(&rk.PublicKey)
	if err != nil {
		return nil, err
	}
	if base64.StdEncoding.EncodeToString(pub) != browser.ChromiumKey {
		return nil, fmt.Errorf("the public half of %s does not match ChromiumKey", keyFile)
	}
	return rk, nil
}
