package desktop

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
)

// testEnv isolates every XDG dir and the tools on PATH.
func testEnv(t *testing.T) (browser.Env, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root+"/home")
	t.Setenv("XDG_DATA_HOME", root+"/data")
	t.Setenv("XDG_CONFIG_HOME", root+"/config")
	t.Setenv("XDG_STATE_HOME", root+"/state")
	t.Setenv("XDG_DATA_DIRS", root+"/dirs")
	dir := testutil.FakeXDG(t)
	return browser.EnvFromOS(), dir
}

func testIcons() fstest.MapFS {
	m := fstest.MapFS{"lazyaria.svg": {Data: []byte("<svg/>")}}
	for _, n := range []string{"16", "32", "48", "64", "128", "256"} {
		m[n+".png"] = &fstest.MapFile{Data: []byte("png" + n)}
	}
	return m
}

func TestExecQuoteRoundTrip(t *testing.T) {
	for _, p := range []string{"/usr/bin/lazyaria", "/opt/a b/bin/lazyaria", "/x/100%/lazyaria", `/x/q"uote/$HOME/back\slash/lazyaria`} {
		for name, f := range map[string]func(string) (string, error){"app": appEntry, "links": linksEntry} {
			c, err := f(p)
			if err != nil {
				t.Fatalf("%s %q: %v", name, p, err)
			}
			if got := entryExe(c); got != p {
				t.Errorf("%s: entryExe = %q, want %q\n%s", name, got, p, c)
			}
		}
	}
	e, _ := testEnv(t)
	err := func() error { _, err := Install(e, "/x/new\nline", testIcons()); return err }()
	if err == nil || !strings.Contains(err.Error(), "contains a newline") {
		t.Errorf("Install newline path err = %v", err)
	}
}
