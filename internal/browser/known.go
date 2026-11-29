package browser

import "path/filepath"

// Kind is the browser engine family.
type Kind int

const (
	Chromium Kind = iota
	Firefox
)

// Browser is one supported browser.
type Browser struct {
	ID, Name string
	Kind     Kind
	Bins     []string
	// Tested is false for browsers lazyaria has no copy of to try.
	Tested bool
}

// Known lists the supported browsers, in the order they are reported.
var Known = []Browser{
	{"chromium", "Chromium", Chromium, []string{"chromium", "chromium-browser"}, true},
	{"helium", "Helium", Chromium, []string{"helium-browser", "helium"}, true},
	{"chrome", "Chrome", Chromium, []string{"google-chrome-stable", "google-chrome"}, false},
	{"brave", "Brave", Chromium, []string{"brave", "brave-browser"}, false},
	{"vivaldi", "Vivaldi", Chromium, []string{"vivaldi-stable", "vivaldi"}, false},
	{"firefox", "Firefox", Firefox, []string{"firefox"}, true},
	{"zen", "Zen", Firefox, []string{"zen-browser", "zen"}, true},
}

// ByID finds a known browser.
func ByID(id string) (Browser, bool) {
	for _, b := range Known {
		if b.ID == id {
			return b, true
		}
	}
	return Browser{}, false
}

// IDs lists the known ids, for messages.
func IDs() []string {
	ids := make([]string, len(Known))
	for i, b := range Known {
		ids[i] = b.ID
	}
	return ids
}

// candidates are the user data dirs to try, best first.
func (e Env) candidates(b Browser) []string {
	h, cfg := e.home(), e.configHome()
	if e.GOOS == "darwin" {
		as := filepath.Join(h, "Library", "Application Support")
		m := map[string][]string{
			"chromium": {"Chromium"}, "helium": {"net.imput.helium"}, "chrome": {"Google/Chrome"},
			"brave": {"BraveSoftware/Brave-Browser"}, "vivaldi": {"Vivaldi"},
			"firefox": {"Firefox"}, "zen": {"zen"},
		}[b.ID]
		var out []string
		for _, d := range m {
			out = append(out, filepath.Join(as, d))
		}
		return out
	}
	switch b.ID {
	case "chromium":
		return []string{filepath.Join(cfg, "chromium")}
	case "helium":
		return []string{filepath.Join(cfg, "net.imput.helium")}
	case "chrome":
		return []string{filepath.Join(cfg, "google-chrome")}
	case "brave":
		return []string{filepath.Join(cfg, "BraveSoftware", "Brave-Browser")}
	case "vivaldi":
		return []string{filepath.Join(cfg, "vivaldi")}
	case "firefox":
		return []string{filepath.Join(h, ".mozilla", "firefox"), filepath.Join(cfg, "mozilla", "firefox")}
	case "zen":
		return []string{filepath.Join(cfg, "zen"), filepath.Join(h, ".zen")}
	}
	return nil
}

// UserDataDir is the browser's profile root, or "" when it has none here.
func (e Env) UserDataDir(b Browser) string {
	for _, d := range e.candidates(b) {
		if isDir(d) {
			return d
		}
	}
	return ""
}

// HostManifestPath is where the browser looks for our native host manifest.
func (e Env) HostManifestPath(b Browser) string {
	name := HostName + ".json"
	if b.Kind == Chromium {
		if udd := e.UserDataDir(b); udd != "" {
			return filepath.Join(udd, "NativeMessagingHosts", name)
		}
		return ""
	}
	if e.GOOS == "darwin" {
		return filepath.Join(e.home(), "Library", "Application Support", "Mozilla", "NativeMessagingHosts", name)
	}
	return filepath.Join(e.home(), ".mozilla", "native-messaging-hosts", name)
}

// externalPath is our External Extensions file (Chromium family).
func (e Env) externalPath(b Browser) string {
	udd := e.UserDataDir(b)
	if udd == "" {
		return ""
	}
	return filepath.Join(udd, "External Extensions", ChromiumID()+".json")
}

func (e Env) sandboxDirs(b Browser) []string {
	h := e.home()
	var out []string
	if app := map[string]string{
		"chromium": "org.chromium.Chromium", "chrome": "com.google.Chrome", "brave": "com.brave.Browser",
		"vivaldi": "com.vivaldi.Vivaldi", "firefox": "org.mozilla.firefox", "zen": "app.zen_browser.zen",
	}[b.ID]; app != "" {
		out = append(out, filepath.Join(h, ".var", "app", app))
	}
	if s := map[string]string{"chromium": "chromium", "firefox": "firefox"}[b.ID]; s != "" {
		out = append(out, filepath.Join(h, "snap", s))
	}
	return out
}

func (e Env) sandboxed(b Browser) bool {
	for _, d := range e.sandboxDirs(b) {
		if isDir(d) {
			return true
		}
	}
	return false
}

// native reports whether a copy lazyaria can reach is installed: a binary on
// PATH and a profile dir (on macOS the dir alone, as binaries are not on PATH).
func (e Env) native(b Browser) bool {
	if e.UserDataDir(b) == "" {
		return false
	}
	if e.GOOS == "darwin" {
		return true
	}
	for _, bin := range b.Bins {
		if _, err := e.LookPath(bin); err == nil {
			return true
		}
	}
	return false
}

// Detect lists the installed browsers. One that exists only as a Flatpak or
// Snap is listed too; its status is Unsupported.
func Detect(e Env) []Browser {
	var out []Browser
	for _, b := range Known {
		if e.native(b) || e.sandboxed(b) {
			out = append(out, b)
		}
	}
	return out
}

// binary is the first of the browser's commands found on PATH.
func (e Env) binary(b Browser) string {
	for _, bin := range b.Bins {
		if p, err := e.LookPath(bin); err == nil {
			return p
		}
	}
	return ""
}
