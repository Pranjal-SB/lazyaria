package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// FakeXDG puts fake xdg-mime, update-desktop-database and notify-send in a
// new temp dir and prepends it to PATH (t.Setenv). Each logs its argv, one
// call per line, to <dir>/<tool>.log. The scripts use shell builtins only.
func FakeXDG(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for _, tool := range []string{"xdg-mime", "update-desktop-database", "notify-send"} {
		script := "#!/bin/sh\necho \"$*\" >> '" + filepath.Join(dir, tool+".log") + "'\n"
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}
