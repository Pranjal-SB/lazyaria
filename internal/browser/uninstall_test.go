package browser

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func geckoEnv(t *testing.T) Env {
	e := testEnv(t, "firefox", "zen")
	mustWrite(t, filepath.Join(e.home(), ".mozilla", "firefox", "profiles.ini"), "")
	mustWrite(t, filepath.Join(e.configHome(), "zen", "profiles.ini"), "")
	return e
}

// Firefox and Zen read the same host file; removing Zen must not cut Firefox off.
func TestUninstallKeepsSharedGeckoManifest(t *testing.T) {
	e := geckoEnv(t)
	if _, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "dev"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := Uninstall(e, &out, "zen"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{e.HostManifestPath(mustB(t, "firefox")), WrapperPath(e)} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed while Firefox still uses it", p)
		}
	}
	if !strings.Contains(out.String(), "kept") || !strings.Contains(out.String(), "Firefox") {
		t.Errorf("no line about the kept file: %q", out.String())
	}
	out.Reset()
	if _, err := Uninstall(e, &out, "firefox", "zen"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.HostManifestPath(mustB(t, "firefox"))); err == nil {
		t.Error("the manifest stayed after both were removed")
	}
	if out.Len() != 0 {
		t.Errorf("unexpected output %q", out.String())
	}
}

// A browser that was removed from the machine can still be disconnected by name.
func TestUninstallGoneBrowser(t *testing.T) {
	key := useTestKey(t)
	e, b := chromiumEnv(t)
	crxFile := filepath.Join(t.TempDir(), "x.crx")
	writeCRX(t, crxFile, key, "0.2.0")
	if _, err := Install(context.Background(), e, InstallOptions{Exe: fakeExe(t, t.TempDir()), Version: "0.2.0", CRX: crxFile}, "chromium"); err != nil {
		t.Fatal(err)
	}
	e.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	if _, err := Uninstall(e, nil, "chromium"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{e.HostManifestPath(b), e.externalPath(b), WrapperPath(e), CRXPath(e)} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
	if _, err := Uninstall(e, nil, "netscape"); err == nil {
		t.Error("an unknown id was accepted")
	}
}
