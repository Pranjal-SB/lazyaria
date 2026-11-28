package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The download folder must be a full path to a folder, or empty for the
// default; anything else makes every add fail once the daemon restarts.
// A leading ~ is the home folder.
func TestDownloadDirChecked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	file := filepath.Join(dir, "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		v, want, err string
	}{
		{"", "", ""},
		{dir, dir, ""},
		{filepath.Join(dir, "not-yet"), filepath.Join(dir, "not-yet"), ""},
		{"~/dl", filepath.Join(home, "dl"), ""},
		{"~", home, ""},
		{"dl", "", "not an absolute path"},
		{"~other/dl", "", "not an absolute path"},
		{file, "", "not a folder"},
	} {
		s := defaults()
		err := Set(s, "downloads.dir", tc.v)
		switch {
		case tc.err == "" && err != nil:
			t.Errorf("%q refused: %v", tc.v, err)
		case tc.err == "" && s.Downloads.Dir != tc.want:
			t.Errorf("%q became %q, want %q", tc.v, s.Downloads.Dir, tc.want)
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%q: %v, want an error saying %q", tc.v, err, tc.err)
		}
	}
}

// A hand-written ~/Downloads in the file or the environment just works.
func TestDownloadDirTildeInFileAndEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s, _, _, err := Load(writeCfg(t, "[downloads]\ndir = \"~/dl\"\n"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Downloads.Dir != filepath.Join(home, "dl") {
		t.Errorf("file: dir %q", s.Downloads.Dir)
	}
	s, _, _, err = Load("", []string{"LAZYARIA_DOWNLOADS_DIR=~/env"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Downloads.Dir != filepath.Join(home, "env") {
		t.Errorf("env: dir %q", s.Downloads.Dir)
	}
	if _, _, _, err := Load(writeCfg(t, "[downloads]\ndir = \"dl\"\n"), nil, nil, nil); err == nil || !strings.Contains(err.Error(), "not an absolute path") {
		t.Errorf("a relative folder in the file: %v", err)
	}
}
