package update

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// maxArchive caps a release download; a real one is about 10 MB.
const maxArchive = 200 << 20

// Asset is the release archive for this platform, as .goreleaser.yaml names it.
func Asset() string { return "lazyaria_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz" }

// OldPath is where Install keeps the binary it replaced.
func OldPath(exe string) string { return exe + ".old" }

// Install downloads version, checks it against checksums.txt, runs it once
// and puts it at exe. The binary it replaces stays at OldPath(exe). A
// running lazyaria keeps running its old code until it re-executes.
func (c *Client) Install(ctx context.Context, version, exe string) error {
	if runtime.GOOS == "windows" {
		return errors.New("lazyaria cannot replace itself on Windows")
	}
	if _, err := parseTag(version); err != nil {
		return err
	}
	// os.Executable can name the laria link (macOS); replace what it points to.
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	archive, err := c.FetchAsset(ctx, version, Asset(), maxArchive)
	if err != nil {
		return err
	}

	// A temp file in the same folder, so the final rename is atomic.
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".lazyaria.new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once it is renamed
	err = extractFile(archive, "lazyaria", tmp)
	if err == nil {
		err = tmp.Chmod(0o755)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("unpack %s: %w", Asset(), err)
	}
	if err := smoke(ctx, tmp.Name(), version); err != nil {
		return err
	}
	// Copy rather than rename the running binary away: on Linux the
	// process's path then still names exe, which the re-exec runs.
	if err := copyFile(exe, OldPath(exe)); err != nil {
		return fmt.Errorf("keep the old binary: %w", err)
	}
	if err := os.Rename(tmp.Name(), exe); err != nil {
		return err
	}
	cacheCRX(archive, version)
	return nil
}

// FetchAsset downloads one asset of a release and checks it against the
// release's checksums.txt. An asset that is not listed is refused.
func (c *Client) FetchAsset(ctx context.Context, version, name string, max int64) ([]byte, error) {
	url := c.Base + "/download/v" + version + "/"
	sums, err := c.get(ctx, url+"checksums.txt", 1<<20)
	if err != nil {
		return nil, fmt.Errorf("download checksums.txt: %w", err)
	}
	want, err := sumFor(sums, name)
	if err != nil {
		return nil, err
	}
	data, err := c.get(ctx, url+name, max)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("checksum mismatch for %s (got %x, want %s); nothing was installed", name, got, want)
	}
	return data, nil
}

// cacheCRX keeps the browser extension from a release archive where
// `laria browser install` looks for it. It is best effort: an archive
// without one, or a cache folder that cannot be written, is not an update
// failure, and `browser install` downloads the file when it needs it.
func cacheCRX(archive []byte, version string) {
	// Only a connected browser needs it; its wrapper is DataDir/nm-host (see
	// browser.WrapperPath, which this package cannot import).
	if _, err := os.Stat(filepath.Join(DataDir(os.Getenv), "nm-host")); err != nil {
		return
	}
	var b bytes.Buffer
	if extractFile(archive, "lazyaria.crx", &b) != nil {
		return
	}
	keep := CRXCachePath(os.Getenv, version)
	if writeAtomic(keep, b.Bytes(), 0o644) != nil {
		return
	}
	olds, _ := filepath.Glob(filepath.Join(DataDir(os.Getenv), "lazyaria-*.crx"))
	for _, p := range olds {
		if p != keep {
			os.Remove(p)
		}
	}
}

// sumFor finds name's sha256 in a checksums.txt.
func sumFor(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 && f[1] == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("%s is not listed in checksums.txt; nothing was installed", name)
}

// extractFile writes the archive's file called name to w: a regular file at
// the top (or ./name). Links and anything else are skipped.
func extractFile(archive []byte, name string, w io.Writer) error {
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return fmt.Errorf("no %s in the archive", name)
			}
			return err
		}
		if path.Clean(h.Name) == name && h.Typeflag == tar.TypeReg {
			_, err = io.Copy(w, io.LimitReader(tr, maxArchive))
			return err
		}
	}
}

// smoke runs `<bin> version`, which must print the expected version.
func smoke(ctx context.Context, bin, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return fmt.Errorf("the new binary does not run (%w); nothing was installed", err)
	}
	// "lazyaria <version> (protocol <n>)"
	if f := strings.Fields(string(out)); len(f) < 2 || f[1] != version {
		return fmt.Errorf("the new binary says %q, not version %s; nothing was installed", strings.TrimSpace(string(out)), version)
	}
	return nil
}

// copyFile copies src to dst through a temp file, so dst is whole or absent.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".lazyaria.old-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, in)
	if err == nil {
		err = tmp.Chmod(0o755)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
