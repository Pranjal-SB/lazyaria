// Package opener opens a downloaded file or folder with the user's
// programs. A downloaded file was named and written by a server, so
// anything that could run code opens its folder instead.
package opener

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// runnable are extensions that a file manager or opener may run as a
// program, or that install one, whatever the file's mode says.
var runnable = []string{
	".desktop", ".sh", ".bash", ".zsh", ".fish", ".csh", ".ksh", ".command",
	".py", ".pyw", ".pl", ".rb", ".php", ".js", ".jar", ".appimage", ".run",
	".exe", ".msi", ".com", ".scr", ".bat", ".cmd", ".ps1", ".vbs", ".wsf",
	".lnk", ".reg", ".apk", ".flatpakref",
}

// Target is what to open for path. Symlinks are resolved first. A folder
// opens as itself. A file opens as itself only when it is a regular file
// with no execute bit, its name has no runnable extension, and it stays
// in its own folder; anything else gives its folder. folder says the
// target is a folder.
func Target(path string) (target string, folder bool, err error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", false, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false, err
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return "", false, err
	}
	if fi.IsDir() {
		return path, true, nil
	}
	if !fi.Mode().IsRegular() || fi.Mode()&0o111 != 0 || isRunnable(path) || isRunnable(resolved) || filepath.Dir(resolved) != dir {
		return dir, true, nil
	}
	return resolved, false, nil
}

func isRunnable(name string) bool {
	return slices.Contains(runnable, strings.ToLower(filepath.Ext(name)))
}

// Command is tmpl's words with path as one more argument. No shell reads
// it, so nothing in path is ever run.
// shortcut: open_command is split on spaces, so quoted arguments are not supported; upgrade if someone needs them
func Command(tmpl, path string) (*exec.Cmd, error) {
	words := strings.Fields(tmpl)
	if len(words) == 0 {
		return nil, errors.New("no command to open files with; set ui.open_command")
	}
	return exec.Command(words[0], append(words[1:], path)...), nil
}
