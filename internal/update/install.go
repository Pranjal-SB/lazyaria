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
	url := c.Base + "/download/v" + version + "/"
	sums, err := c.get(ctx, url+"checksums.txt", 1<<20)
	if err != nil {
		return fmt.Errorf("download checksums.txt: %w", err)
	}
	want, err := sumFor(sums, Asset())
	if err != nil {
		return err
	}
	archive, err := c.get(ctx, url+Asset(), maxArchive)
	if err != nil {
		return fmt.Errorf("download %s: %w", Asset(), err)
	}
	if got := sha256.Sum256(archive); hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("checksum mismatch for %s (got %x, want %s); nothing was installed", Asset(), got, want)
	}

	// A temp file in the same folder, so the final rename is atomic.
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".lazyaria.new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once it is renamed
	err = extract(archive, tmp)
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
	return os.Rename(tmp.Name(), exe)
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

// extract writes the archive's lazyaria binary to w: a regular file named
// lazyaria (or ./lazyaria) at the top. Links and anything else are skipped.
func extract(archive []byte, w io.Writer) error {
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return errors.New("no lazyaria binary in the archive")
			}
			return err
		}
		if path.Clean(h.Name) == "lazyaria" && h.Typeflag == tar.TypeReg {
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
