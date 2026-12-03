package daemon

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// Details is one job's full view (jobs.details).
type Details struct {
	Job      *store.Job    `json:"job"`
	Files    []DetailFile  `json:"files"`
	Servers  []string      `json:"servers"` // current URIs, credentials stripped
	Peers    int           `json:"peers"`
	PeerList []DetailPeer  `json:"peer_list"` // while the torrent runs; Peers stays the count
	Trackers [][]string    `json:"trackers"`  // tiers of scheme://host only
	DHT      bool          `json:"dht"`       // bt.enable_dht
	Segments []int         `json:"segments"`  // percent done per cell; null when unknown
	Pieces   int           `json:"pieces"`
	Events   []DetailEvent `json:"events"` // the newest 20, oldest first
}

type DetailFile struct {
	Path     string `json:"path"`
	Length   int64  `json:"length"`
	Done     int64  `json:"done"`
	Selected bool   `json:"selected"`
}

type DetailPeer struct {
	Addr     string `json:"addr"`   // host:port
	Client   string `json:"client"` // "" when the peer id names no known client
	Down     int64  `json:"down"`
	Up       int64  `json:"up"`
	Progress int    `json:"progress"` // percent of the torrent the peer has
	Seeder   bool   `json:"seeder"`
}

type DetailEvent struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

const maxDetailEvents = 20

// Segments folds a piece bitfield (hex, high bit first = piece 0) into
// cells, each the percent of its pieces that are done. With more cells
// than pieces a piece spans several cells. Bits past pieces are ignored,
// pieces past the bitfield count as not done. No pieces gives nil.
func Segments(bitfield string, pieces, cells int) []int {
	if pieces <= 0 || cells <= 0 {
		return nil
	}
	done := func(p int) bool {
		if p/4 >= len(bitfield) {
			return false
		}
		v, ok := hexVal(bitfield[p/4])
		return ok && v&(8>>(p%4)) != 0
	}
	out := make([]int, cells)
	for i := range out {
		lo, hi := i*pieces/cells, (i+1)*pieces/cells
		hi = max(hi, lo+1) // more cells than pieces: the cell shows its piece
		n := 0
		for p := lo; p < min(hi, len(bitfield)*4); p++ {
			if done(p) {
				n++
			}
		}
		out[i] = n * 100 / (hi - lo)
	}
	return out
}

func hexVal(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// trackerHost is scheme://host[:port] of a tracker URL, or "" when it does
// not parse: the path and query often carry a private tracker's passkey.
func trackerHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Details returns job id with its files, sources, piece map in cells
// (clamped to 1..512) and recent events. A finished job's map is full
// without asking the engine; a job the engine does not know, or one with
// no pieces yet, has none.
func (m *Manager) Details(ctx context.Context, id string, cells int) (Details, error) {
	cells = min(max(cells, 1), 512)
	j, err := m.st.GetJob(ctx, id)
	if err != nil {
		return Details{}, err
	}
	j.Torrent = nil
	d := Details{Job: m.decorate(j)}
	evs, err := m.st.Events(ctx, id)
	if err != nil {
		m.log.Warn("details: events", "job", id, "err", err)
	}
	for _, e := range evs[max(len(evs)-maxDetailEvents, 0):] {
		d.Events = append(d.Events, DetailEvent{At: e.At, Kind: e.Kind, Detail: e.Detail})
	}
	switch {
	case j.State == store.Done:
		d.Segments = make([]int, cells)
		for i := range d.Segments {
			d.Segments[i] = 100
		}
		return d, nil
	case j.EngineRef == nil:
		return d, nil
	}
	ed, err := m.e.Details(ctx, refOf(j))
	if err != nil {
		m.log.Debug("details: engine", "job", id, "err", err)
		return d, nil
	}
	for _, f := range ed.Files {
		d.Files = append(d.Files, DetailFile{Path: f.Path, Length: f.Length, Done: f.Done, Selected: f.Selected})
	}
	for _, s := range ed.Servers {
		clean, _, _ := textutil.SplitUserinfo(s.URI)
		d.Servers = append(d.Servers, clean)
	}
	d.Peers, d.Pieces = len(ed.Peers), ed.Pieces
	if j.Kind == "torrent" || j.Kind == "magnet" {
		d.DHT = m.s.Load().BT.EnableDHT
		for _, t := range ed.Trackers {
			var tier []string
			for _, u := range t {
				if h := trackerHost(u); h != "" {
					tier = append(tier, h)
				}
			}
			if len(tier) > 0 {
				d.Trackers = append(d.Trackers, tier)
			}
		}
		for _, p := range ed.Peers {
			d.PeerList = append(d.PeerList, DetailPeer{Addr: net.JoinHostPort(p.IP, strconv.FormatInt(p.Port, 10)),
				Client: peerClient(p.PeerID), Down: p.Down, Up: p.Up, Seeder: p.Seeder,
				Progress: peerProgress(p.Bitfield, ed.Pieces, p.Seeder)})
		}
	}
	d.Segments = Segments(ed.Bitfield, ed.Pieces, cells)
	return d, nil
}
