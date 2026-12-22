package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/aria2"
)

func TestWithToolDirs(t *testing.T) {
	has := map[string]bool{"/opt/homebrew/bin": true, "/usr/local/bin": true}
	exists := func(p string) bool { return has[p] }
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
	sep := string(filepath.ListSeparator)
	for _, c := range []struct{ name, path, want string }{
		{"minimal macOS path", "/usr/bin" + sep + "/bin", "/usr/bin" + sep + "/bin" + sep + "/opt/homebrew/bin" + sep + "/usr/local/bin"},
		{"already there stays put", "/usr/local/bin" + sep + "/usr/bin", "/usr/local/bin" + sep + "/usr/bin" + sep + "/opt/homebrew/bin"},
		{"all present", "/opt/homebrew/bin" + sep + "/usr/local/bin", "/opt/homebrew/bin" + sep + "/usr/local/bin"},
		{"empty path", "", "/opt/homebrew/bin" + sep + "/usr/local/bin"},
	} {
		if got := withToolDirs(c.path, dirs, exists); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestToolDirsLetTheDaemonFindAria2(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "aria2c"), []byte("#!/bin/sh\necho 'aria2 version 1.37.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := aria2.CheckVersion("aria2c"); err == nil {
		t.Fatal("aria2c was found without its directory on PATH")
	}
	t.Setenv("PATH", withToolDirs(os.Getenv("PATH"), []string{bin}, func(string) bool { return true }))
	if v, err := aria2.CheckVersion("aria2c"); err != nil || v == "" {
		t.Fatalf("aria2c not found with its directory added: %q, %v", v, err)
	}
}
