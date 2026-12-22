package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// macToolDirs are where Homebrew (Apple Silicon and Intel) and MacPorts put
// tools such as aria2c, yt-dlp and node.
var macToolDirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}

// withToolDirs returns path followed by those of dirs that exist and are not
// in it, so the user's own entries keep their order.
func withToolDirs(path string, dirs []string, exists func(string) bool) string {
	have := filepath.SplitList(path)
	for _, d := range dirs {
		if !slices.Contains(have, d) && exists(d) {
			have = append(have, d)
		}
	}
	return strings.Join(have, string(filepath.ListSeparator))
}

// addToolDirs puts the package manager directories on the daemon's PATH on
// macOS. A program a browser or the Dock starts there gets only /usr/bin:/bin:
// /usr/sbin:/sbin, and the daemon inherits it from the native messaging host.
func addToolDirs() {
	if runtime.GOOS != "darwin" {
		return
	}
	isDir := func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
	os.Setenv("PATH", withToolDirs(os.Getenv("PATH"), macToolDirs, isDir))
}
