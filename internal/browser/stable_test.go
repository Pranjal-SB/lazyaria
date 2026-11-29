package browser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// With mise or linuxbrew the running binary is a versioned path that goes
// away on cleanup; the wrapper must name the PATH entry that points at it.
func TestWrapperUsesStablePath(t *testing.T) {
	key := useTestKey(t)
	e, _ := chromiumEnv(t)
	dir := t.TempDir()
	real := fakeExe(t, filepath.Join(dir, "versions", "0.2.0"))
	link := filepath.Join(dir, "bin", "lazyaria")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	e.LookPath = func(n string) (string, error) {
		if n == "lazyaria" {
			return link, nil
		}
		return "/usr/bin/" + n, nil
	}
	crxFile := filepath.Join(t.TempDir(), "x.crx")
	writeCRX(t, crxFile, key, "0.2.0")
	if _, err := Install(context.Background(), e, InstallOptions{Exe: real, Version: "0.2.0", CRX: crxFile}, "chromium"); err != nil {
		t.Fatal(err)
	}
	if got := wrapperExe(WrapperPath(e)); got != link {
		t.Fatalf("wrapper runs %q, want the PATH entry %q", got, link)
	}
	if changed, err := Refresh(e, real, "0.2.0"); changed || err != nil {
		t.Errorf("refresh rewrote a stable wrapper: changed=%v err=%v", changed, err)
	}
	// A different binary on PATH is not ours: use the path we were given.
	other := fakeExe(t, t.TempDir())
	e.LookPath = func(string) (string, error) { return link, nil }
	if _, err := Install(context.Background(), e, InstallOptions{Exe: other, Version: "0.2.0", CRX: crxFile}, "chromium"); err != nil {
		t.Fatal(err)
	}
	if got := wrapperExe(WrapperPath(e)); got != other {
		t.Errorf("wrapper runs %q, want %q", got, other)
	}
}
