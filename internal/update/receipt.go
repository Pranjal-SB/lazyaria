package update

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Receipt is what install.sh writes after it installs lazyaria.
type Receipt struct {
	Source  string `json:"source"` // "script"
	Path    string `json:"path"`
	Version string `json:"version"`
}

// DataDir is $XDG_DATA_HOME/lazyaria, where install.sh keeps its receipt.
func DataDir(getenv func(string) string) string {
	data := getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(getenv("HOME"), ".local", "share")
	}
	return filepath.Join(data, "lazyaria")
}

// ReceiptPath is $XDG_DATA_HOME/lazyaria/install.json, as install.sh writes it.
func ReceiptPath(getenv func(string) string) string {
	return filepath.Join(DataDir(getenv), "install.json")
}

// CRXCachePath is where a verified browser extension of one version is kept.
func CRXCachePath(getenv func(string) string, version string) string {
	return filepath.Join(DataDir(getenv), "lazyaria-"+version+".crx")
}

func readReceipt(path string) (Receipt, error) {
	var r Receipt
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	return r, err
}

// setReceiptVersion records version in the receipt, if there is one.
func setReceiptVersion(path, version string) error {
	r, err := readReceipt(path)
	if err != nil {
		return nil
	}
	r.Version = version
	b, _ := json.Marshal(r)
	return writeAtomic(path, append(b, '\n'), 0o644)
}

// Eligible says why this binary may not replace itself, or "" when it may:
// it is a release build, the install script put it at exe, and its folder
// is writable. Anything else belongs to a package manager or to the user.
func Eligible(source, exe, receipt string) string {
	if runtime.GOOS == "windows" {
		return "lazyaria cannot replace itself on Windows"
	}
	if source != "release" {
		return "this lazyaria was not installed from a release"
	}
	r, err := readReceipt(receipt)
	if err != nil || r.Source != "script" {
		return "this lazyaria was not installed by the install script"
	}
	got, err1 := filepath.EvalSymlinks(exe)
	want, err2 := filepath.EvalSymlinks(r.Path)
	if err1 != nil || err2 != nil || got != want {
		return fmt.Sprintf("the install script put lazyaria at %s, but this one is %s", r.Path, exe)
	}
	f, err := os.CreateTemp(filepath.Dir(got), ".lazyaria.probe-*")
	if err != nil {
		return fmt.Sprintf("%s is not writable", filepath.Dir(got))
	}
	f.Close()
	os.Remove(f.Name())
	return ""
}

// InstallScript is the command that installs or updates lazyaria.
const InstallScript = "curl -fsSL https://pranjal-sb.github.io/lazyaria/install.sh | sh"

// Hint is the command that updates a lazyaria that does not update itself,
// guessed from how it was built and where it lives. A wrong guess only
// changes the hint.
func Hint(source, exe string) string {
	exe = filepath.ToSlash(exe)
	switch {
	case source == "homebrew" || strings.Contains(exe, "/Cellar/") || strings.Contains(exe, "/Caskroom/") ||
		strings.Contains(exe, "linuxbrew") || strings.HasPrefix(exe, "/opt/homebrew/"):
		return "brew upgrade lazyaria"
	case source == "aur" || strings.HasPrefix(exe, "/usr/bin/") && fileExists("/etc/arch-release"):
		return "your AUR helper, for example: yay -Syu lazyaria-bin"
	case strings.HasPrefix(exe, "/usr/bin/"):
		return "your package manager"
	case source == "":
		return "go install github.com/Pranjal-SB/lazyaria@latest"
	}
	return InstallScript
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// writeAtomic writes b to path through a temp file in the same folder.
func writeAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(perm)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
