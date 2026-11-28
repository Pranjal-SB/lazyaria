package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The download folder must be a full path to a folder, or empty for the
// default; anything else makes every add fail once the daemon restarts.
func TestDownloadDirChecked(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		v, err string
	}{
		{"", ""},
		{dir, ""},
		{filepath.Join(dir, "not-yet"), ""},
		{"dl", "absolute"},
		{"~/dl", "absolute"},
		{file, "not a folder"},
	} {
		err := Set(defaults(), "downloads.dir", tc.v)
		switch {
		case tc.err == "" && err != nil:
			t.Errorf("%q refused: %v", tc.v, err)
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%q: %v, want an error saying %q", tc.v, err, tc.err)
		}
	}
}
