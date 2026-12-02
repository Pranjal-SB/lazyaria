package desktop

import (
	"os"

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
	return s
}
