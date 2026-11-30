package demo

import (
	"encoding/json"

	"github.com/Pranjal-SB/lazyaria/internal/aria2"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// What aria2 reports for a link the server no longer honours; the daemon
// files it under the link-expired kind (see daemon.classify).
const expiredMsg = "The response status is not successful. status=403"

// beatSt is what a beat says one job looks like at one progress.
type beatSt struct {
	frac       float64 // share of the file done
	state      store.State
	conns      int
	staged     bool
	engineDown bool
	url        string // query added to the job's link
	errKind    string
	errCode    int
	errMsg     string
}

// ramp is v rising from 0 at from to 1 at to.
func ramp(v, from, to float64) float64 { return min(max((v-from)/(to-from), 0), 1) }

// seg is one stretch of a beat: the share done rises from f0 to f1 between
// from and to. The page reads the same table (see BeatsJSON), so its chips
// and the live terminal cannot disagree.
type seg struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	F0    float64 `json:"f0"`
	F1    float64 `json:"f1"`
	Label string  `json:"label,omitempty"` // what the section shows while the job is stuck
	Down  bool    `json:"down,omitempty"`  // the engine is restarting
	url   string
	fail  bool
}

// beatSegs holds every beat's stretches in order; a progress past the last
// stretch stays on it. A beat missing here is the plain one.
var beatSegs = map[string][]seg{
	"plain": {{To: 0.6, F1: 1}, {From: 0.6, To: 1, F0: 1, F1: 1}},
	"expired": {
		{To: 0.3, F1: 0.44, url: "?sig=old"},
		{From: 0.3, To: 0.6, F0: 0.44, F1: 0.44, url: "?sig=old", fail: true, Label: "link expired"},
		{From: 0.6, To: 0.9, F0: 0.44, F1: 1, url: "?sig=new"},
		{From: 0.9, To: 1, F0: 1, F1: 1, url: "?sig=new"},
	},
	"crash": {
		{To: 0.3, F1: 0.6},
		{From: 0.3, To: 0.55, F0: 0.6, F1: 0.6, Down: true, Label: "aria2 restarting"},
		{From: 0.55, To: 0.9, F0: 0.6, F1: 1},
		{From: 0.9, To: 1, F0: 1, F1: 1},
	},
}

// segsOf is the stretches of beat; the beats with none are plain.
func segsOf(beat string) []seg {
	if ss, ok := beatSegs[beat]; ok {
		return ss
	}
	return beatSegs["plain"]
}

func segAt(beat string, p float64) seg {
	ss := segsOf(beat)
	for _, s := range ss {
		if p < s.To {
			return s
		}
	}
	return ss[len(ss)-1]
}

func (s seg) frac(p float64) float64 { return s.F0 + (s.F1-s.F0)*ramp(p, s.From, s.To) }

func beatState(beat string, p float64) beatSt {
	st := beatSt{state: store.Active, conns: 1}
	if beat == "shell" {
		return beatSt{frac: 1, state: store.Done, conns: 1}
	}
	if p <= 0 {
		st.state = store.Queued
		return st
	}
	switch beat {
	case "connections":
		st.conns = 8
	case "staging":
		st.staged = true
	}
	sg := segAt(beat, p)
	st.frac, st.url, st.engineDown = sg.frac(p), sg.url, sg.Down
	if sg.fail {
		st.state = store.Error
		st.errKind, st.errCode, st.errMsg = "link-expired", int(aria2.ErrHTTPProtocol), expiredMsg
	}
	return st
}

// BeatsJSON is the beat table for the page: for each beat its stretches, and
// whether the job already shows done at progress 0 (a shell job).
func BeatsJSON() ([]byte, error) {
	out := map[string]any{}
	for _, k := range beatKinds {
		out[k] = map[string]any{"doneAtZero": k == "shell", "segs": segsOf(k)}
	}
	b, err := json.MarshalIndent(out, "", "  ")
	return append(b, '\n'), err
}
