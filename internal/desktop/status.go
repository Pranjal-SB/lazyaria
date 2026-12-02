package desktop

import (
	"os"
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// StatusAll reports the given parts (none: both, App first).
func StatusAll(e browser.Env, ps ...Part) []Status {
	var out []Status
	for _, p := range parts(ps) {
		out = append(out, status(e, p))
	}
	return out
}

func status(e browser.Env, p Part) Status {
	s := Status{Part: p, Name: p.name()}
	b, err := os.ReadFile(p.file(e))
	if err != nil {
		s.State = NotInstalled
		s.Fix = "run `laria desktop install " + string(p) + "`"
		return s
	}
	s.Detail = p.file(e)
	exe := entryExe(string(b))
	if st, err := os.Stat(exe); exe == "" || err != nil || !st.Mode().IsRegular() {
		s.State = Broken
		s.Detail = "runs " + exe + ", which is not there"
		s.Fix = "run `laria desktop install " + string(p) + "`"
		return s
	}
	s.State = Installed
	if p == Links {
		linksStatus(e, &s)
	}
	return s
}

func linksStatus(e browser.Env, s *Status) {
	if _, err := e.LookPath("xdg-mime"); err != nil {
		s.State = NotDefault
		s.Detail = "installed, but xdg-mime is missing, so lazyaria is not the default"
		s.Fix = "install xdg-utils, then run `laria desktop install links`"
		return
	}
	for _, t := range linkTypes {
		if cur, _ := queryDefault(e, t); cur != browser.DesktopLinksID {
			who := strings.TrimSuffix(cur, ".desktop")
			if who == "" {
				who = "no app"
			}
			s.State = NotDefault
			s.Detail = "installed, but " + who + " opens them"
			s.Fix = "run `laria desktop install links` to make lazyaria the default again"
			return
		}
	}
	s.State = Default
	s.Detail = "opens magnet links and .torrent files"
}
