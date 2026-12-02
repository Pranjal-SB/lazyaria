package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testEnv is a temp HOME with the named binaries "on PATH".
func testEnv(t *testing.T, bins ...string) Env {
	t.Helper()
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	return Env{
		Getenv: func(k string) string { return env[k] },
		LookPath: func(n string) (string, error) {
			for _, b := range bins {
				if b == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", os.ErrNotExist
		},
		GOOS: "linux",
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustB(t *testing.T, id string) Browser {
	t.Helper()
	b, ok := ByID(id)
	if !ok {
		t.Fatal(id)
	}
	return b
}

// writeOurFiles lays down what a working install leaves, by hand.
func writeOurFiles(t *testing.T, e Env, b Browser) {
	t.Helper()
	exe := filepath.Join(e.home(), "bin", "lazyaria")
	mustWrite(t, exe, "x")
	mustWrite(t, WrapperPath(e), wrapperScript(exe))
	m, _ := json.Marshal(map[string]any{"name": HostName, "path": WrapperPath(e)})
	mustWrite(t, e.HostManifestPath(b), string(m))
	if b.Kind == Chromium {
		mustWrite(t, CRXPath(e), "crx")
		x, _ := json.Marshal(map[string]string{"external_crx": CRXPath(e), "external_version": "0.2.0"})
		mustWrite(t, e.externalPath(b), string(x))
	}
}

func TestDetectNeedsBinaryAndDir(t *testing.T) {
	e := testEnv(t, "chromium", "firefox")
	mustWrite(t, filepath.Join(e.configHome(), "chromium", "Default", "Preferences"), "{}")
	got := Detect(e)
	if len(got) != 1 || got[0].ID != "chromium" {
		t.Fatalf("Detect = %v, want only chromium (firefox has no dir)", got)
	}
	// A dir with no binary is not detected.
	mustWrite(t, filepath.Join(e.configHome(), "vivaldi", "x"), "")
	if got := Detect(e); len(got) != 1 {
		t.Fatalf("a dir alone detected %v", got)
	}
}

func TestDetectFlatpakUnsupported(t *testing.T) {
	e := testEnv(t)
	mustWrite(t, filepath.Join(e.home(), ".var", "app", "org.mozilla.firefox", "x"), "")
	mustWrite(t, filepath.Join(e.home(), "snap", "chromium", "x"), "")
	st := StatusAll(e)
	if len(st) != 2 {
		t.Fatalf("StatusAll = %v", st)
	}
	for _, s := range st {
		if s.State != Unsupported || !strings.Contains(s.Detail, "Flatpak and Snap") {
			t.Errorf("%s: %+v", s.ID, s)
		}
	}
}

func TestStatusChromiumStates(t *testing.T) {
	id := ChromiumID()
	prefs := func(settings, uninstalls string) string {
		return `{"extensions":{"settings":{` + settings + `},"external_uninstalls":[` + uninstalls + `]}}`
	}
	cases := []struct {
		name  string
		setup func(t *testing.T, e Env, b Browser)
		want  State
	}{
		{"not connected", func(t *testing.T, e Env, b Browser) {}, NotConnected},
		{"removed", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(e.UserDataDir(b), "Default", "Preferences"), prefs("", `"`+id+`"`))
		}, Removed},
		{"removed, only secure prefs", func(t *testing.T, e Env, b Browser) {
			mustWrite(t, filepath.Join(e.UserDataDir(b), "Default", "Secure Preferences"), prefs("", `"`+id+`"`))
			writeOurFiles(t, e, b)
		}, Removed},
		{"broken: wrapper exe gone", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			os.Remove(filepath.Join(e.home(), "bin", "lazyaria"))
		}, Broken},
		{"broken: host manifest gone", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			os.Remove(e.HostManifestPath(b))
		}, Broken},
		{"broken: crx gone", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			os.Remove(CRXPath(e))
		}, Broken},
		{"connected", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(e.UserDataDir(b), "Default", "Preferences"), prefs(`"`+id+`":{"disable_reasons":[]}`, ""))
		}, Connected},
		{"connected, int zero reasons, in a second profile", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(e.UserDataDir(b), "Profile 1", "Secure Preferences"), prefs(`"`+id+`":{"disable_reasons":0}`, ""))
		}, Connected},
		{"disabled", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(e.UserDataDir(b), "Default", "Preferences"), prefs(`"`+id+`":{"disable_reasons":1}`, ""))
		}, Disabled},
		{"restart", func(t *testing.T, e Env, b Browser) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(e.UserDataDir(b), "Default", "Preferences"), prefs("", ""))
		}, Restart},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := testEnv(t, "chromium")
			b := mustB(t, "chromium")
			if err := os.MkdirAll(filepath.Join(e.configHome(), "chromium"), 0o755); err != nil {
				t.Fatal(err)
			}
			c.setup(t, e, b)
			s := StatusOf(e, b)
			if s.State != c.want {
				t.Fatalf("state = %s (%s), want %s", s.State, s.Detail, c.want)
			}
			if s.State != Connected && s.State != Restart && s.Fix == "" && s.State != Removed {
				t.Errorf("no fix for %s", s.State)
			}
			if s.State == Restart && !strings.Contains(s.Detail, "restart Chromium") {
				t.Errorf("detail = %q", s.Detail)
			}
		})
	}
}

func TestStatusFirefoxStates(t *testing.T) {
	ext := func(addon string) string { return `{"addons":[` + addon + `]}` }
	ours := func(active, disabled string) string {
		return `{"id":"` + GeckoID + `","active":` + active + `,"userDisabled":` + disabled + `}`
	}
	cases := []struct {
		name  string
		files func(t *testing.T, e Env, b Browser, prof string)
		want  State
	}{
		{"no manifest, add-on not published", func(t *testing.T, e Env, b Browser, prof string) {}, AddonPending},
		{"absent", func(t *testing.T, e Env, b Browser, prof string) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(prof, "extensions.json"), ext(`{"id":"other@x","active":true}`))
		}, AddonPending},
		{"active", func(t *testing.T, e Env, b Browser, prof string) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(prof, "extensions.json"), ext(ours("true", "false")))
		}, Connected},
		{"disabled", func(t *testing.T, e Env, b Browser, prof string) {
			writeOurFiles(t, e, b)
			mustWrite(t, filepath.Join(prof, "extensions.json"), ext(ours("false", "true")))
		}, Disabled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := testEnv(t, "firefox")
			b := mustB(t, "firefox")
			udd := filepath.Join(e.home(), ".mozilla", "firefox")
			mustWrite(t, filepath.Join(udd, "profiles.ini"), "[Profile0]\nName=x\nIsRelative=1\nPath=abc.default\n")
			c.files(t, e, b, filepath.Join(udd, "abc.default"))
			s := StatusOf(e, b)
			if s.State != c.want {
				t.Fatalf("state = %s (%s), want %s", s.State, s.Detail, c.want)
			}
			if c.want == AddonPending && !strings.Contains(s.Detail, "not published yet") {
				t.Errorf("detail = %q", s.Detail)
			}
		})
	}
}

func TestStatusUntestedLabel(t *testing.T) {
	e := testEnv(t, "brave")
	mustWrite(t, filepath.Join(e.configHome(), "BraveSoftware", "Brave-Browser", "Default", "Preferences"), "{}")
	st := StatusAll(e)
	if len(st) != 1 || st[0].ID != "brave" || !strings.HasSuffix(st[0].Detail, "(untested)") || st[0].Tested {
		t.Fatalf("got %+v", st)
	}
}

func TestDarwinPaths(t *testing.T) {
	e := testEnv(t)
	e.GOOS = "darwin"
	want := filepath.Join(e.home(), "Library", "Application Support", "Chromium")
	if err := os.MkdirAll(want, 0o755); err != nil {
		t.Fatal(err)
	}
	b := mustB(t, "chromium")
	if got := e.UserDataDir(b); got != want {
		t.Fatalf("UserDataDir = %q, want %q", got, want)
	}
	if got := e.HostManifestPath(mustB(t, "firefox")); !strings.Contains(got, filepath.Join("Mozilla", "NativeMessagingHosts")) {
		t.Fatalf("firefox host path = %q", got)
	}
	if d := Detect(e); len(d) != 1 || d[0].ID != "chromium" {
		t.Fatalf("Detect = %v", d)
	}
}

func TestWrapperRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "w")
	for _, exe := range []string{"/usr/bin/lazyaria", "/a/it's dir/lazyaria"} {
		mustWrite(t, p, wrapperScript(exe))
		if got := wrapperExe(p); got != exe {
			t.Errorf("wrapperExe = %q, want %q", got, exe)
		}
	}
}

func TestStatusOffer(t *testing.T) {
	e := testEnv(t, "chromium", "firefox")
	mustWrite(t, filepath.Join(e.configHome(), "chromium", "Default", "Preferences"), "{}")
	mustWrite(t, filepath.Join(e.home(), ".mozilla", "firefox", "profiles.ini"), "")
	got := map[string]bool{}
	for _, s := range StatusAll(e) {
		got[s.ID] = s.Offer
	}
	// Firefox cannot finish while there is no add-on to install.
	if !got["chromium"] || got["firefox"] {
		t.Fatalf("offer = %v, want chromium only", got)
	}
	writeOurFiles(t, e, mustB(t, "chromium"))
	mustWrite(t, filepath.Join(e.configHome(), "chromium", "Default", "Preferences"),
		`{"extensions":{"settings":{"`+ChromiumID()+`":{}}}}`)
	if s := StatusOf(e, mustB(t, "chromium")); s.Offer {
		t.Fatalf("a connected browser is offered: %+v", s)
	}
}
