package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

const (
	qbit   = "org.qbittorrent.qBittorrent.desktop"
	magnet = "x-scheme-handler/magnet"
	torr   = "application/x-bittorrent"
)

// linksEnv is testEnv plus an installed qbittorrent entry, a system
// mimeapps.list when system is set, and a lazyaria binary.
func linksEnv(t *testing.T, system bool) (e browser.Env, exe string) {
	t.Helper()
	e, _ = testEnv(t)
	dirs := os.Getenv("XDG_DATA_DIRS")
	if err := os.MkdirAll(filepath.Join(dirs, "applications"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs, "applications", qbit), []byte("[Desktop Entry]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if system {
		sys := filepath.Join(t.TempDir(), "mimeapps.list")
		body := "[Default Applications]\n" + magnet + "=" + qbit + ";\n" + torr + "=" + qbit + ";\n"
		if err := os.WriteFile(sys, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("FAKE_XDG_SYSTEM", sys)
	}
	return e, fakeBin(t, filepath.Join(t.TempDir(), "opt", "lazyaria"))
}

func query(t *testing.T, typ string) string {
	t.Helper()
	out, err := exec.Command("xdg-mime", "query", "default", typ).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func userList(e browser.Env) string {
	return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "mimeapps.list")
}

func recordFile() string {
	return filepath.Join(os.Getenv("XDG_STATE_HOME"), "lazyaria", "desktop-links.json")
}

func record(t *testing.T) map[string]string {
	t.Helper()
	m := map[string]string{}
	if err := json.Unmarshal([]byte(read(t, recordFile())), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func install(t *testing.T, e browser.Env, exe string) {
	t.Helper()
	if _, err := Install(e, exe, testIcons(), Links); err != nil {
		t.Fatal(err)
	}
}

func TestClaimRecordsPrevious(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	for _, typ := range linkTypes {
		if got := query(t, typ); got != "in.psbhatnagar.lazyaria.links.desktop" {
			t.Errorf("%s default = %q", typ, got)
		}
		if got := record(t)[typ]; got != qbit {
			t.Errorf("record[%s] = %q", typ, got)
		}
	}
	if st := StatusAll(e, Links)[0]; st.State != Default {
		t.Errorf("status = %+v", st)
	}
}

func TestInstallReturnsPostClaimStatus(t *testing.T) {
	e, exe := linksEnv(t, true)
	st, err := Install(e, exe, testIcons(), Links)
	if err != nil || len(st) != 1 || st[0].State != Default {
		t.Errorf("status = %+v, err = %v", st, err)
	}
}

func TestDropKeepsLinesNotOurs(t *testing.T) {
	in := "[Default Applications]\n" + magnet + "=\n" + torr + "=a.desktop;;b.desktop;\n"
	if got := dropID(in, "us.desktop", linkTypes); got != in {
		t.Errorf("changed:\n%s", got)
	}
}

func TestClaimNullRecord(t *testing.T) {
	e, exe := linksEnv(t, true)
	if err := os.MkdirAll(filepath.Dir(recordFile()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordFile(), []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}
	install(t, e, exe)
	if got := record(t)[magnet]; got != qbit {
		t.Errorf("record = %q", got)
	}
}

func TestClaimQueryFailureKeepsRecord(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	t.Setenv("FAKE_XDG_FAIL", "query")
	install(t, e, exe)
	for _, typ := range linkTypes {
		if got := record(t)[typ]; got != qbit {
			t.Errorf("record[%s] = %q", typ, got)
		}
	}
}

func TestUninstallRetriesFailedRestore(t *testing.T) {
	e, exe := linksEnv(t, false)
	if err := exec.Command("xdg-mime", "default", qbit, magnet, torr).Run(); err != nil {
		t.Fatal(err)
	}
	install(t, e, exe)
	t.Setenv("FAKE_XDG_FAIL", "default")
	if _, err := Uninstall(e, Links); err == nil {
		t.Fatal("want error from failing xdg-mime default")
	}
	t.Setenv("FAKE_XDG_FAIL", "")
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	for _, typ := range linkTypes {
		if got := query(t, typ); got != qbit {
			t.Errorf("%s = %q", typ, got)
		}
	}
	if exists(recordFile()) {
		t.Error("record not removed")
	}
}

func TestReinstallKeepsRecord(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	install(t, e, exe)
	for _, typ := range linkTypes {
		if got := record(t)[typ]; got != qbit {
			t.Errorf("record[%s] = %q", typ, got)
		}
	}
}

func TestReinstallAfterLaterChoice(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	if err := exec.Command("xdg-mime", "default", "transmission.desktop", magnet).Run(); err != nil {
		t.Fatal(err)
	}
	install(t, e, exe)
	if got := record(t); got[magnet] != "transmission.desktop" || got[torr] != qbit {
		t.Errorf("record = %v", got)
	}
}

func TestUninstallRestoresSystemDefault(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	if got := read(t, userList(e)); strings.Contains(got, "in.psbhatnagar.lazyaria") {
		t.Errorf("user list still names us:\n%s", got)
	}
	for _, typ := range linkTypes {
		if got := query(t, typ); got != qbit {
			t.Errorf("%s default = %q", typ, got)
		}
	}
	for _, p := range []string{recordFile(), Links.file(e)} {
		if exists(p) {
			t.Errorf("%s still there", p)
		}
	}
}

func TestUninstallRestoresUserDefault(t *testing.T) {
	e, exe := linksEnv(t, false)
	if err := exec.Command("xdg-mime", "default", qbit, magnet, torr).Run(); err != nil {
		t.Fatal(err)
	}
	install(t, e, exe)
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	got := read(t, userList(e))
	for _, typ := range linkTypes {
		if !strings.Contains(got, typ+"="+qbit) {
			t.Errorf("%s not given back:\n%s", typ, got)
		}
	}
	if strings.Contains(got, "in.psbhatnagar.lazyaria") {
		t.Errorf("still names us:\n%s", got)
	}
}

func TestUninstallPreviousGone(t *testing.T) {
	e, exe := linksEnv(t, false)
	if err := exec.Command("xdg-mime", "default", qbit, magnet, torr).Run(); err != nil {
		t.Fatal(err)
	}
	install(t, e, exe)
	if err := os.Remove(filepath.Join(os.Getenv("XDG_DATA_DIRS"), "applications", qbit)); err != nil {
		t.Fatal(err)
	}
	us := "in.psbhatnagar.lazyaria.links.desktop"
	before := "# keep me\n[Added Associations]\n" + magnet + "=" + us + ";x.desktop;\ntext/plain=a.desktop;\n\n" +
		"[Default Applications]\ntext/html=b.desktop;\n" + magnet + "=" + us + ";\n" + torr + "=" + us + ";\n[Other]\n" + magnet + "=" + us + ";\n"
	if err := os.WriteFile(userList(e), []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(before, magnet+"="+us+";\n"+torr+"="+us+";\n[Other]", "[Other]", 1)
	if got := read(t, userList(e)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestUninstallKeepsLaterChoice(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	if err := exec.Command("xdg-mime", "default", "transmission.desktop", magnet).Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	if got := query(t, magnet); got != "transmission.desktop" {
		t.Errorf("magnet = %q", got)
	}
	if got := query(t, torr); got != qbit {
		t.Errorf("torrent = %q", got)
	}
}

func TestDropFromList(t *testing.T) {
	us := "in.psbhatnagar.lazyaria.links.desktop"
	in := "[Default Applications]\n" + magnet + "=" + us + ";other.desktop;\n" + torr + "=" + us + ";\ntext/html=" + us + ";\n"
	want := "[Default Applications]\n" + magnet + "=other.desktop;\ntext/html=" + us + ";\n"
	if got := dropID(in, us, linkTypes); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInstallLinksWithoutXdgMime(t *testing.T) {
	e, tools := testEnv(t)
	if err := os.Remove(filepath.Join(tools, "xdg-mime")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	exe := fakeBin(t, filepath.Join(t.TempDir(), "opt", "lazyaria"))
	st, err := Install(e, exe, testIcons(), Links)
	if !errors.Is(err, ErrNoXdgMime) {
		t.Fatalf("err = %v", err)
	}
	if !exists(Links.file(e)) {
		t.Error("links file not written")
	}
	if len(st) != 1 || st[0].State != NotDefault || !strings.Contains(st[0].Fix, "xdg-utils") {
		t.Errorf("status = %+v", st)
	}
	us := "in.psbhatnagar.lazyaria.links.desktop"
	if err := os.MkdirAll(filepath.Dir(userList(e)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userList(e), []byte("[Default Applications]\n"+magnet+"="+us+";\ntext/html=b.desktop;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	if got := read(t, userList(e)); got != "[Default Applications]\ntext/html=b.desktop;\n" {
		t.Errorf("list = %q", got)
	}
}

func TestStatusNotDefault(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	if err := exec.Command("xdg-mime", "default", qbit, magnet).Run(); err != nil {
		t.Fatal(err)
	}
	st := StatusAll(e, Links)[0]
	if st.State != NotDefault || st.Detail != "installed, but org.qbittorrent.qBittorrent opens them" ||
		st.Fix != "run `laria desktop install links` to make lazyaria the default again" {
		t.Errorf("status = %+v", st)
	}
}

func TestReinstallAfterFailedRestoreKeepsPrevious(t *testing.T) {
	e, exe := linksEnv(t, false)
	if err := exec.Command("xdg-mime", "default", qbit, magnet, torr).Run(); err != nil {
		t.Fatal(err)
	}
	install(t, e, exe)
	t.Setenv("FAKE_XDG_FAIL", "default")
	if _, err := Uninstall(e, Links); err == nil {
		t.Fatal("want error from failing xdg-mime default")
	}
	t.Setenv("FAKE_XDG_FAIL", "")
	install(t, e, exe)
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	for _, typ := range linkTypes {
		if got := query(t, typ); got != qbit {
			t.Errorf("%s = %q, want %q", typ, got, qbit)
		}
	}
}

func TestUninstallQueryFailureKeepsLaterChoice(t *testing.T) {
	e, exe := linksEnv(t, true)
	install(t, e, exe)
	if err := exec.Command("xdg-mime", "default", "transmission.desktop", magnet).Run(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_XDG_FAIL", "query")
	if _, err := Uninstall(e, Links); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_XDG_FAIL", "")
	if got := query(t, magnet); got != "transmission.desktop" {
		t.Errorf("magnet = %q", got)
	}
	if got := read(t, userList(e)); strings.Contains(got, "in.psbhatnagar.lazyaria") {
		t.Errorf("list still names us:\n%s", got)
	}
}
