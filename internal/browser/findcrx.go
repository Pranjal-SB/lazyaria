package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

// InstallOptions say what to install and where the extension file may come from.
type InstallOptions struct {
	Exe, Version string // the running binary and buildinfo.Version
	CRX          string // --crx override; "" searches
	// Fetch downloads a checksum-verified CRX; nil means local files only.
	Fetch func(ctx context.Context, version string) ([]byte, error)
}

// ExpectedID is the extension ID a CRX must be signed for. Tests replace it,
// as only the release key can sign for ChromiumID.
var ExpectedID = ChromiumID

// verifyCRX checks that data is a CRX signed with our key; version "" skips
// the version check.
func verifyCRX(data []byte, version string) error {
	id, _, err := crx.Parse(data)
	if err != nil {
		return err
	}
	if id != ExpectedID() {
		return fmt.Errorf("signed for another extension (%s)", id)
	}
	got, err := crx.Manifest(data)
	if err != nil {
		return err
	}
	if version != "" && got != version {
		return fmt.Errorf("it is version %s, not %s", got, version)
	}
	return nil
}

// FindCRX returns a verified CRX path for o.Version: the --crx file, then
// the one next to the binary, the packaged one, the cache, and last a
// download (which is cached).
func FindCRX(ctx context.Context, e Env, o InstallOptions) (string, error) {
	if o.CRX != "" {
		b, err := os.ReadFile(o.CRX)
		if err == nil {
			err = verifyCRX(b, "")
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w", o.CRX, err)
		}
		return o.CRX, nil
	}
	if o.Version == "dev" {
		return "", errors.New("this is a development build, which has no signed extension; build one with `go run ./tools/extbuild` and pass --crx")
	}
	cache := filepath.Join(DataDir(e), "lazyaria-"+o.Version+".crx")
	var cands []string
	if exe, err := filepath.EvalSymlinks(o.Exe); err == nil {
		cands = append(cands, filepath.Join(filepath.Dir(exe), "lazyaria.crx"))
	}
	cands = append(cands, "/usr/share/lazyaria/lazyaria.crx", cache)
	for _, c := range cands {
		if b, err := os.ReadFile(c); err == nil && verifyCRX(b, o.Version) == nil {
			return c, nil
		}
	}
	if o.Fetch == nil {
		return "", fmt.Errorf("no extension file for lazyaria %s found (looked next to the binary, in /usr/share/lazyaria and in %s)", o.Version, DataDir(e))
	}
	b, err := o.Fetch(ctx, o.Version)
	if err == nil {
		err = verifyCRX(b, o.Version)
	}
	if err != nil {
		return "", fmt.Errorf("download the extension: %w", err)
	}
	if err := writeAtomic(cache, b, 0o644); err != nil {
		return "", err
	}
	return cache, nil
}
