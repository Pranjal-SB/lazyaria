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

// beatDef is everything a beat is: its stretches, and what its job looks like
// besides the share done. Both the simulated daemon and the page's table are
// made from it.
type beatDef struct {
	doneAtZero bool // done before the section starts (a shell job)
	conns      int
	staged     bool
	segs       []seg
}

var plainSegs = []seg{{To: 0.6, F1: 1}, {From: 0.6, To: 1, F0: 1, F1: 1}}

var beatDefs = map[string]beatDef{
	"plain":       {conns: 1, segs: plainSegs},
	"connections": {conns: 8, segs: plainSegs},
	"staging":     {conns: 1, staged: true, segs: plainSegs},
	"shell":       {conns: 1, doneAtZero: true, segs: []seg{{To: 1, F0: 1, F1: 1}}},
	"expired": {conns: 1, segs: []seg{
		{To: 0.3, F1: 0.44, url: "?sig=old"},
		{From: 0.3, To: 0.6, F0: 0.44, F1: 0.44, url: "?sig=old", fail: true, Label: "link expired"},
		{From: 0.6, To: 0.9, F0: 0.44, F1: 1, url: "?sig=new"},
		{From: 0.9, To: 1, F0: 1, F1: 1, url: "?sig=new"},
	}},
	"crash": {conns: 1, segs: []seg{
		{To: 0.3, F1: 0.6},
		{From: 0.3, To: 0.55, F0: 0.6, F1: 0.6, Down: true, Label: "aria2 restarting"},
		{From: 0.55, To: 0.9, F0: 0.6, F1: 1},
		{From: 0.9, To: 1, F0: 1, F1: 1},
	}},
}

// segsOf is the stretches of beat.
func segsOf(beat string) []seg { return beatDefs[beat].segs }

func segIndex(beat string, p float64) int {
	ss := segsOf(beat)
	for i, s := range ss {
		if p < s.To {
			return i
		}
	}
	return len(ss) - 1
}

func (s seg) frac(p float64) float64 { return s.F0 + (s.F1-s.F0)*ramp(p, s.From, s.To) }

func beatState(beat string, p float64) beatSt {
	d := beatDefs[beat]
	st := beatSt{state: store.Active, conns: d.conns}
	if p <= 0 {
		if d.doneAtZero {
			st.frac, st.state = 1, store.Done
		} else {
			st.state = store.Queued
		}
		return st
	}
	st.staged = d.staged
	sg := d.segs[segIndex(beat, p)]
	st.frac, st.url, st.engineDown = sg.frac(p), sg.url, sg.Down
	if sg.fail {
		st.state = store.Error
		st.errKind, st.errCode, st.errMsg = "link-expired", int(aria2.ErrHTTPProtocol), expiredMsg
	}
	return st
}

// BeatsJSON is the table the page reads: each beat's stretches and whether
// it is done at progress 0, and the keys of the two sections that are not features.
func BeatsJSON() ([]byte, error) {
	beats := map[string]any{}
	for k, d := range beatDefs {
		beats[k] = map[string]any{"doneAtZero": d.doneAtZero, "segs": d.segs}
	}
	b, err := json.MarshalIndent(map[string]any{
		"beats":    beats,
		"sections": map[string]string{"roadmap": RoadmapSection, "install": InstallSection},
	}, "", "  ")
	return append(b, '\n'), err
}
