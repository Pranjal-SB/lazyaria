package desktop

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// Install writes the entries of the given parts (none: both) and the icons.
// exe is the running binary; the entries name its stable PATH entry.
func Install(e browser.Env, exe string, icons fs.FS, ps ...Part) ([]Status, error) {
	ps = parts(ps)
	exe = browser.StableExe(e, exe)
	entries := make([]string, len(ps))
	for i, p := range ps {
		c, err := p.entry(exe)
		if err != nil {
			return nil, err
		}
		entries[i] = c
	}
	if err := writeIcons(e, icons); err != nil {
		return nil, err
	}
	for i, p := range ps {
		if err := writeAtomic(p.file(e), []byte(entries[i])); err != nil {
			return nil, err
		}
	}
	updateDatabase(e)
	if has(ps, Links) {
		// The files are in place either way; the error says the default is not set.
		err := claim(e)
		return StatusAll(e, ps...), err
	}
	return StatusAll(e, ps...), nil
}

func has(ps []Part, p Part) bool {
	for _, x := range ps {
		if x == p {
			return true
		}
	}
	return false
}

// Uninstall removes the entries of the given parts (none: both), gives the links
// back to the previous handler, and removes the
// icons with the last entry. Files that are not there are fine.
func Uninstall(e browser.Env, ps ...Part) ([]Status, error) {
	ps = parts(ps)
	if has(ps, Links) {
		if err := release(e); err != nil {
			return nil, err
		}
	}
	for _, p := range ps {
		if err := os.Remove(p.file(e)); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	if !exists(App.file(e)) && !exists(Links.file(e)) {
		if err := removeIcons(e); err != nil {
			return nil, err
		}
	}
	updateDatabase(e)
	return StatusAll(e, ps...), nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func writeIcons(e browser.Env, icons fs.FS) error {
	pngs, err := fs.Glob(icons, "*.png")
	if err != nil {
		return err
	}
	for _, f := range pngs {
		n := strings.TrimSuffix(path.Base(f), ".png")
		if err := copyIcon(icons, f, filepath.Join(iconsDir(e), n+"x"+n, "apps", browser.IconName+".png")); err != nil {
			return err
		}
	}
	// Earlier builds also installed a scalable svg that Qt launchers draw wrongly.
	old := filepath.Join(iconsDir(e), "scalable", "apps", browser.IconName+".svg")
	if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func copyIcon(icons fs.FS, from, to string) error {
	b, err := fs.ReadFile(icons, from)
	if err != nil {
		return err
	}
	return writeAtomic(to, b)
}

// removeIcons also deletes the scalable svg that earlier versions installed.
func removeIcons(e browser.Env) error {
	for _, ext := range []string{".png", ".svg"} {
		m, err := filepath.Glob(filepath.Join(iconsDir(e), "*", "apps", browser.IconName+ext))
		if err != nil {
			return err
		}
		for _, f := range m {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// updateDatabase refreshes the desktop database; it is a courtesy, so its
// absence or failure is ignored.
func updateDatabase(e browser.Env) { _ = run(e, "update-desktop-database", AppsDir(e)) }

// run starts a tool from PATH and puts its output in the error.
func run(e browser.Env, name string, args ...string) error {
	p, err := e.LookPath(name)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, p, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// writeAtomic writes through a temp file and a rename, creating the dirs.
func writeAtomic(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".lazyaria-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}
