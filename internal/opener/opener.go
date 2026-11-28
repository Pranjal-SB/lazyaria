// Package opener opens a downloaded file or folder with the user's
// programs. A downloaded file was named and written by a server, so
// anything that could run code opens its folder instead.
package opener

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// runnable are extensions that a file manager or opener may run as a
// program, or that install one, whatever the file's mode says.
var runnable = []string{
	".desktop", ".sh", ".bash", ".zsh", ".fish", ".csh", ".ksh", ".command",
	".py", ".pyw", ".pl", ".rb", ".php", ".js", ".jar", ".appimage", ".run",
	".exe", ".msi", ".com", ".scr", ".bat", ".cmd", ".ps1", ".vbs", ".wsf",
	".lnk", ".reg", ".apk", ".flatpak", ".flatpakref", ".flatpakrepo",
	".deb", ".rpm", ".snap", ".pyz", ".url", ".jnlp",
}

// programHeads start a script, a Linux program or a Windows program.
var programHeads = []string{"#!", "\x7fELF", "MZ"}

// Target is what to open for path. Symlinks are resolved first. A folder
// opens as itself. A file opens as itself only when it is a regular file
// with no execute bit, its name has no runnable extension, it does not
// start like a program, and it stays in its own folder; anything else
// gives its folder. folder says the target is a folder.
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
	if !fi.Mode().IsRegular() || fi.Mode()&0o111 != 0 || isRunnable(path) || isRunnable(resolved) ||
		filepath.Dir(resolved) != dir || isProgram(resolved) {
		return dir, true, nil
	}
	return resolved, false, nil
}

func isRunnable(name string) bool {
	return slices.Contains(runnable, strings.ToLower(filepath.Ext(name)))
}

// isProgram says whether the file starts like a program. A file that
// cannot be read counts as one.
func isProgram(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	head := make([]byte, 4)
	n, _ := io.ReadFull(f, head)
	return slices.ContainsFunc(programHeads, func(p string) bool { return strings.HasPrefix(string(head[:n]), p) })
}

// defaultCommand is ui.open_command's default.
const defaultCommand = "xdg-open"

// Resolve is the command to open with for tmpl. The default xdg-open
// becomes "gio open" when gio is installed: in xdg-open's generic mode a
// terminal program such as an editor runs on the caller's terminal and
// never returns, while gio starts it in a terminal of its own and
// returns at once. Any other command is kept as set.
func Resolve(tmpl string, lookPath func(string) (string, error)) string {
	if strings.TrimSpace(tmpl) != defaultCommand {
		return tmpl
	}
	if _, err := lookPath("gio"); err == nil {
		return "gio open"
	}
	return tmpl
}

// launchWait is how long an opener may take to fail before it counts as
// started.
const launchWait = 2 * time.Second

// Launch starts c in a session of its own, with no terminal: its input
// and output go nowhere, it never draws over the caller's screen, and
// closing the terminal does not stop it. An opener that fails at once,
// such as one with no program for the file type, is reported; one that
// keeps running is left to run.
func Launch(c *exec.Cmd) error {
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(launchWait):
		return nil
	}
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
