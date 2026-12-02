package desktop

import (
	"path/filepath"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

func TestRefreshRewritesExec(t *testing.T) {
	e, _ := testEnv(t)
	dir := t.TempDir()
	a := fakeBin(t, filepath.Join(dir, "a b", "lazyaria"))
	b := fakeBin(t, filepath.Join(dir, "b", "lazyaria"))
	if changed, err := Refresh(e, b, "0.3.0"); changed || err != nil {
		t.Fatalf("nothing installed: changed=%v err=%v", changed, err)
	}
	if _, err := Install(e, a, testIcons()); err != nil {
		t.Fatal(err)
	}
	if changed, err := Refresh(e, b, "0.3.0"); !changed || err != nil {
		t.Fatalf("refresh: changed=%v err=%v", changed, err)
	}
	for _, id := range []string{browser.DesktopAppID, browser.DesktopLinksID} {
		if got := entryExe(read(t, filepath.Join(AppsDir(e), id))); got != b {
			t.Errorf("%s runs %q, want %q", id, got, b)
		}
	}
	if changed, err := Refresh(e, b, "0.3.0"); changed || err != nil {
		t.Errorf("second refresh: changed=%v err=%v", changed, err)
	}
	c := fakeBin(t, filepath.Join(dir, "c", "lazyaria"))
	if changed, _ := Refresh(e, c, "dev"); changed {
		t.Error("dev build rewrote entries")
	}
	if changed, _ := Refresh(e, filepath.Join(dir, "missing"), "0.4.0"); changed {
		t.Error("missing binary rewrote entries")
	}
}

func TestRefreshCreatesNothing(t *testing.T) {
	e, _ := testEnv(t)
	b := fakeBin(t, filepath.Join(t.TempDir(), "lazyaria"))
	Refresh(e, b, "0.3.0")
	if st := StatusAll(e); st[0].State != NotInstalled || st[1].State != NotInstalled {
		t.Errorf("refresh created files: %+v", st)
	}
}

func TestSupported(t *testing.T) {
	for goos, want := range map[string]bool{"linux": true, "freebsd": true, "darwin": false, "windows": false} {
		if got := Supported(browser.Env{GOOS: goos}); got != want {
			t.Errorf("Supported(%s) = %v", goos, got)
		}
	}
}

func TestSession(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want bool
	}{{map[string]string{"DISPLAY": ":0"}, true}, {map[string]string{"WAYLAND_DISPLAY": "w"}, true}, {nil, false}} {
		e := browser.Env{Getenv: func(k string) string { return tc.env[k] }}
		if got := Session(e); got != tc.want {
			t.Errorf("Session(%v) = %v", tc.env, got)
		}
	}
}
