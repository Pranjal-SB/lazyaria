package demo

import (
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
		st.frac = ramp(p, 0, 0.6)
	case "staging":
		st.staged = true
		st.frac = ramp(p, 0, 0.6)
	case "expired":
		st.url = "?sig=old"
		switch {
		case p < 0.3:
			st.frac = 0.44 * ramp(p, 0, 0.3)
		case p < 0.6:
			st.frac, st.state = 0.44, store.Error
			st.errKind, st.errCode, st.errMsg = "link-expired", int(aria2.ErrHTTPProtocol), expiredMsg
		default:
			st.url = "?sig=new"
			st.frac = 0.44 + 0.56*ramp(p, 0.6, 0.9)
		}
	case "crash":
		switch {
		case p < 0.3:
			st.frac = 0.6 * ramp(p, 0, 0.3)
		case p < 0.55:
			st.frac, st.engineDown = 0.6, true
		default:
			st.frac = 0.6 + 0.4*ramp(p, 0.55, 0.9)
		}
	default: // plain
		st.frac = ramp(p, 0, 0.6)
	}
	return st
}
