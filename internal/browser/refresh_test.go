package browser

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

func TestRefreshBumpsVersion(t *testing.T) {
	k := useTestKey(t)
	e, b := chromiumEnv(t)
	first := filepath.Join(t.TempDir(), "a.crx")
	writeCRX(t, first, k, "0.2.0")
	exe := fakeExe(t, t.TempDir())
	if _, err := Install(context.Background(), e, InstallOptions{Exe: exe, Version: "0.2.0", CRX: first}, "chromium"); err != nil {
		t.Fatal(err)
	}
	writeCRX(t, filepath.Join(DataDir(e), "lazyaria-0.2.1.crx"), k, "0.2.1")
	changed, err := Refresh(e, exe, "0.2.1")
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if x := readJSON(t, e.externalPath(b)); x["external_version"] != "0.2.1" {
		t.Errorf("external = %v", x)
	}
	data, _ := os.ReadFile(CRXPath(e))
	if v, err := crx.Manifest(data); err != nil || v != "0.2.1" {
		t.Errorf("lazyaria.crx is %q, %v", v, err)
	}
	if changed, err := Refresh(e, exe, "0.2.1"); changed || err != nil {
		t.Errorf("second refresh: changed=%v err=%v", changed, err)
	}
}

func TestRefreshNoCRXLeavesFiles(t *testing.T) {
	k := useTestKey(t)
	e, b := chromiumEnv(t)
	first := filepath.Join(t.TempDir(), "a.crx")
	writeCRX(t, first, k, "0.2.0")
	exe := fakeExe(t, t.TempDir())
	if _, err := Install(context.Background(), e, InstallOptions{Exe: exe, Version: "0.2.0", CRX: first}, "chromium"); err != nil {
		t.Fatal(err)
	}
	snap := func() map[string][]byte {
		m := map[string][]byte{}
		for _, p := range listFiles(t, e.home()) {
			m[p], _ = os.ReadFile(p)
		}
		return m
	}
	before := snap()
	changed, err := Refresh(e, fakeExe(t, t.TempDir()), "0.2.1")
	if changed || err == nil {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	after := snap()
	if len(before) != len(after) {
		t.Fatal("files appeared or went")
	}
	for p, b := range before {
		if !bytes.Equal(b, after[p]) {
			t.Errorf("%s changed", p)
		}
	}
	_ = b
}

func TestRefreshMovesWrapper(t *testing.T) {
	k := useTestKey(t)
	e, _ := chromiumEnv(t)
	first := filepath.Join(t.TempDir(), "a.crx")
	writeCRX(t, first, k, "0.2.0")
	if _, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "0.2.0", CRX: first}, "chromium"); err != nil {
		t.Fatal(err)
	}
	newExe := fakeExe(t, t.TempDir())
	changed, err := Refresh(e, newExe, "0.2.0")
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if got := wrapperExe(WrapperPath(e)); got != newExe {
		t.Errorf("wrapper runs %q, want %q", got, newExe)
	}
}

func TestRefreshDevNoop(t *testing.T) {
	e, _ := chromiumEnv(t)
	if changed, err := Refresh(e, "/x", "dev"); changed || err != nil {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
}

func TestRefreshNothingInstalled(t *testing.T) {
	e, _ := chromiumEnv(t)
	before := listFiles(t, e.home())
	if changed, err := Refresh(e, fakeExe(t, t.TempDir()), "0.2.1"); changed || err != nil {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if after := listFiles(t, e.home()); len(after) != len(before) {
		t.Errorf("files appeared: %v", after)
	}
	if _, err := os.Stat(DataDir(e)); err == nil {
		t.Error("the data dir was created")
	}
}

// A host file of ours that names a wrapper in another data dir means Refresh
// is looking in the wrong place; the daemon logs that.
func TestWrapperElsewhere(t *testing.T) {
	k := useTestKey(t)
	e, _ := chromiumEnv(t)
	first := filepath.Join(t.TempDir(), "a.crx")
	writeCRX(t, first, k, "0.2.0")
	if _, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "0.2.0", CRX: first}, "chromium"); err != nil {
		t.Fatal(err)
	}
	if WrapperElsewhere(e) {
		t.Error("reported elsewhere for the installer's own data dir")
	}
	home := e.Getenv
	e.Getenv = func(k string) string {
		if k == "XDG_DATA_HOME" {
			return t.TempDir()
		}
		return home(k)
	}
	if !WrapperElsewhere(e) {
		t.Error("a different data dir was not noticed")
	}
}
