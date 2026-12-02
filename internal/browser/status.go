package browser

import (
	"encoding/json"
	"os"
)

// State says how far a browser is from capturing downloads.
type State string

const (
	Connected    State = "connected"
	Restart      State = "restart"
	Disabled     State = "disabled"
	Removed      State = "removed"
	NotConnected State = "not_connected"
	AddonPending State = "addon_pending"
	Broken       State = "broken"
	Unsupported  State = "unsupported"
)

// Status is one browser's state, with a reason and a fix when it is not
// connected.
type Status struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  State  `json:"state"`
	Tested bool   `json:"tested"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
	// Offer says a connect is worth asking for: the browser is not
	// connected or is broken, and a connect can finish. Firefox cannot
	// until the add-on is published.
	Offer bool `json:"offer"`
}

const sandboxDetail = "native messaging is blocked for Flatpak and Snap browsers; install the browser from your distribution's packages"

// StatusAll is StatusOf for every detected browser.
func StatusAll(e Env) []Status {
	var out []Status
	for _, b := range Detect(e) {
		out = append(out, StatusOf(e, b))
	}
	return out
}

// StatusOf reads the files on disk; it never starts anything.
func StatusOf(e Env, b Browser) Status {
	s := Status{ID: b.ID, Name: b.Name, Tested: b.Tested}
	s.State, s.Detail, s.Fix = e.state(b)
	s.Offer = (s.State == NotConnected || s.State == Broken) && !(b.Kind == Firefox && AMOURL == "")
	if !b.Tested {
		if s.Detail == "" {
			s.Detail = "(untested)"
		} else {
			s.Detail += " (untested)"
		}
	}
	return s
}

func (e Env) state(b Browser) (st State, detail, fix string) {
	if !e.native(b) {
		if e.sandboxed(b) {
			return Unsupported, sandboxDetail, ""
		}
		return NotConnected, "not installed here", ""
	}
	install := "run `laria browser install " + b.ID + "`"
	manifest := e.HostManifestPath(b)
	_, merr := os.Stat(manifest)
	hostThere := merr == nil
	if b.Kind == Firefox {
		if !hostThere {
			if AMOURL == "" {
				return AddonPending, "the Firefox add-on is not published yet", ""
			}
			return NotConnected, "not connected", "run `laria browser install`"
		}
		if why := e.hostBroken(manifest); why != "" {
			return Broken, why, install
		}
		f := readFirefox(e.UserDataDir(b))
		switch {
		case f.active:
			return Connected, "connected", ""
		case f.present:
			return Disabled, "the add-on is turned off", "turn it on in " + b.Name + "'s add-ons page"
		case AMOURL == "":
			return AddonPending, "the Firefox add-on is not published yet", ""
		}
		return AddonPending, "the add-on is not installed yet", "open " + AMOURL + " in " + b.Name + " and add it"
	}

	ext := e.externalPath(b)
	_, xerr := os.Stat(ext)
	if !hostThere && xerr != nil {
		return NotConnected, "not connected", "run `laria browser install`"
	}
	facts := readChromium(e.UserDataDir(b), ChromiumID())
	if facts.removed {
		return Removed, "you removed the extension",
			"you removed it in " + b.Name + "; it is not added again by itself. Open " + b.Name +
				"'s extensions page, turn on Developer mode and drop " + CRXPath(e) + " onto it."
	}
	if !hostThere {
		return Broken, "the host manifest is missing", install
	}
	if why := e.hostBroken(manifest); why != "" {
		return Broken, why, install
	}
	if xerr != nil {
		return Broken, "the extension file is missing", install
	}
	var x struct {
		CRX string `json:"external_crx"`
	}
	if b, err := os.ReadFile(ext); err != nil || json.Unmarshal(b, &x) != nil || !fileExists(x.CRX) {
		return Broken, "the extension file is missing", install
	}
	switch {
	case facts.present && facts.disabled:
		return Disabled, "the extension is turned off", "turn it on in " + b.Name + "'s extensions page"
	case facts.present:
		return Connected, "connected", ""
	}
	return Restart, "restart " + b.Name + " to finish", ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return p != "" && err == nil && st.Mode().IsRegular()
}

// hostBroken says what is wrong with a host manifest, or "" when the
// wrapper it names is there and runs a binary that exists.
func (e Env) hostBroken(manifest string) string {
	var m struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	if b, err := os.ReadFile(manifest); err != nil || json.Unmarshal(b, &m) != nil || m.Name != HostName {
		return "the host manifest is not readable"
	}
	if !fileExists(m.Path) {
		return "the host wrapper " + m.Path + " is missing"
	}
	if exe := wrapperExe(m.Path); exe == "" || !fileExists(exe) {
		return "the lazyaria binary the wrapper runs is missing"
	}
	return ""
}
