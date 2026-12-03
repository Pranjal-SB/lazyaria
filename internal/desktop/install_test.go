package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeBin(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallWritesEntries(t *testing.T) {
	e, tools := testEnv(t)
	exe := fakeBin(t, filepath.Join(t.TempDir(), "opt", "a b", "lazyaria"))
	if _, err := Install(e, exe, testIcons()); err != nil {
		t.Fatal(err)
	}
	app := read(t, filepath.Join(AppsDir(e), "in.psbhatnagar.lazyaria.desktop"))
	for _, l := range []string{"[Desktop Entry]", "Type=Application", "Name=lazyaria", "GenericName=Download manager",
		`Exec="` + exe + `"`, "Terminal=true", "Icon=in.psbhatnagar.lazyaria", "Categories=Network;FileTransfer;", "Keywords=download;aria2;torrent;"} {
		if !strings.Contains("\n"+app, "\n"+l+"\n") {
			t.Errorf("app entry lacks line %q:\n%s", l, app)
		}
	}
	links := read(t, filepath.Join(AppsDir(e), "in.psbhatnagar.lazyaria.links.desktop"))
	for _, l := range []string{"NoDisplay=true", "Terminal=false", `Exec="` + exe + `" open-link %u`, "MimeType=x-scheme-handler/magnet;application/x-bittorrent;"} {
		if !strings.Contains("\n"+links, "\n"+l+"\n") {
			t.Errorf("links entry lacks line %q:\n%s", l, links)
		}
	}
	data := os.Getenv("XDG_DATA_HOME")
	for _, n := range []string{"16", "32", "48", "64", "128", "256", "512"} {
		p := filepath.Join(data, "icons", "hicolor", n+"x"+n, "apps", "in.psbhatnagar.lazyaria.png")
		if got := read(t, p); got != "png"+n {
			t.Errorf("%s = %q", p, got)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "icons", "hicolor", "scalable")); !os.IsNotExist(err) {
		t.Errorf("install made a scalable icon dir: %v", err)
	}
	if got := read(t, filepath.Join(tools, "update-desktop-database.log")); !strings.Contains(got, AppsDir(e)) {
		t.Errorf("update-desktop-database log = %q", got)
	}
}

func TestInstallRemovesLeftoverScalableIcon(t *testing.T) {
	e, _ := testEnv(t)
	old := filepath.Join(os.Getenv("XDG_DATA_HOME"), "icons", "hicolor", "scalable", "apps", "in.psbhatnagar.lazyaria.svg")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := fakeBin(t, filepath.Join(t.TempDir(), "lazyaria"))
	if _, err := Install(e, exe, testIcons(), App); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("leftover svg still there (%v)", err)
	}
}

func TestInstallUsesStablePath(t *testing.T) {
	e, _ := testEnv(t)
	dir := t.TempDir()
	real := fakeBin(t, filepath.Join(dir, "versions", "0.2.0"))
	link := filepath.Join(dir, "bin", "lazyaria")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(link)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := Install(e, real, testIcons()); err != nil {
		t.Fatal(err)
	}
	if got := entryExe(read(t, filepath.Join(AppsDir(e), "in.psbhatnagar.lazyaria.desktop"))); got != link {
		t.Errorf("Exec names %q, want PATH entry %q", got, link)
	}
}

func TestInstallWithoutUpdateDesktopDatabase(t *testing.T) {
	e, tools := testEnv(t)
	if err := os.Remove(filepath.Join(tools, "update-desktop-database")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	exe := fakeBin(t, filepath.Join(t.TempDir(), "lazyaria"))
	if _, err := Install(e, exe, testIcons()); err != nil {
		t.Fatal(err)
	}
}

func TestStatus(t *testing.T) {
	e, _ := testEnv(t)
	st := StatusAll(e)
	if len(st) != 2 || st[0].Part != App || st[1].Part != Links {
		t.Fatalf("rows = %+v", st)
	}
	for i, p := range []string{"app", "links"} {
		if st[i].State != NotInstalled || st[i].Fix != "run `laria desktop install "+p+"`" {
			t.Errorf("row %d = %+v", i, st[i])
		}
	}
	exe := fakeBin(t, filepath.Join(t.TempDir(), "lazyaria"))
	if _, err := Install(e, exe, testIcons(), App); err != nil {
		t.Fatal(err)
	}
	st = StatusAll(e)
	if st[0].State != Installed || st[1].State != NotInstalled {
		t.Fatalf("after install app: %+v", st)
	}
	if got := StatusAll(e, Links); len(got) != 1 || got[0].Part != Links {
		t.Errorf("StatusAll(Links) = %+v", got)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	st = StatusAll(e, App)
	if st[0].State != Broken || st[0].Fix != "run `laria desktop install app`" {
		t.Errorf("broken row = %+v", st[0])
	}
}

func TestUninstallRemovesOnlyOurs(t *testing.T) {
	e, _ := testEnv(t)
	if _, err := Uninstall(e); err != nil {
		t.Fatalf("uninstall of nothing: %v", err)
	}
	exe := fakeBin(t, filepath.Join(t.TempDir(), "lazyaria"))
	if _, err := Install(e, exe, testIcons()); err != nil {
		t.Fatal(err)
	}
	foo := filepath.Join(AppsDir(e), "foo.desktop")
	if err := os.WriteFile(foo, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(os.Getenv("XDG_DATA_HOME"), "icons", "hicolor", "48x48", "apps", "foo.png")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(os.Getenv("XDG_DATA_HOME"), "icons", "hicolor", "scalable", "apps", "in.psbhatnagar.lazyaria.svg")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(os.Getenv("XDG_DATA_HOME"), "icons", "hicolor", "48x48", "apps", "in.psbhatnagar.lazyaria.png")
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(icon); err != nil {
		t.Errorf("icon went while the app entry remains: %v", err)
	}
	if _, err := Uninstall(e, App); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{icon, legacy, filepath.Join(AppsDir(e), "in.psbhatnagar.lazyaria.desktop"), filepath.Join(AppsDir(e), "in.psbhatnagar.lazyaria.links.desktop")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there (%v)", p, err)
		}
	}
	for _, p := range []string{foo, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s gone: %v", p, err)
		}
	}
	if _, err := Uninstall(e); err != nil {
		t.Errorf("second uninstall: %v", err)
	}
}
