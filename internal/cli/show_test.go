package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

func sampleDetails(f *fake) {
	at := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	f.details = daemon.Details{
		Files:    []daemon.DetailFile{{Path: "/dl/debian.iso", Length: 4 << 30, Done: 1 << 30, Selected: true}},
		Servers:  []string{"https://example.com/debian.iso"},
		Segments: []int{100, 100, 40, 0, 0, 0, 0, 0},
		Pieces:   2048,
		Events:   []daemon.DetailEvent{{At: at, Kind: "added"}, {At: at.Add(time.Minute), Kind: "active"}},
	}
}

func TestShowGolden(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	sampleDetails(f)
	code, out, errOut := run(t, Show, "", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	golden(t, "show.golden", out)
	code, out, errOut = run(t, Show, "", "--json", "1")
	if code != 0 || !json.Valid([]byte(out)) {
		t.Fatalf("exit %d, stdout %q: %s", code, out, errOut)
	}
	golden(t, "show.json", out)
}

func TestShowByNumber(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	sampleDetails(f)
	if code, out, errOut := run(t, Show, "", "#2"); code != 0 || !strings.HasPrefix(out, "#2 x\n") {
		t.Fatalf("exit %d, stdout %q: %s", code, out, errOut)
	}
	if f.detailsID != f.jobs[1].ID {
		t.Fatalf("details asked for %q, want job #2 %s", f.detailsID, f.jobs[1].ID)
	}
	if code, _, _ := run(t, Show, "", "1", "2"); code != 2 {
		t.Fatalf("two jobs: exit %d, want 2", code)
	}
}

// A finished job has a full map but no piece count from the engine.
func TestShowFinishedNoPieceCount(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	f.details = daemon.Details{Segments: []int{100, 100, 100, 100}}
	code, out, errOut := run(t, Show, "", "1")
	if code != 0 || strings.Contains(out, "0 pieces") || !strings.Contains(out, "████") {
		t.Fatalf("exit %d, stdout %q: %s; want the map without a piece count", code, out, errOut)
	}
}

func TestShowPeersAndTrackers(t *testing.T) {
	f := startFake(t)
	f.jobs = sampleJobs()
	f.details = daemon.Details{Peers: 1,
		PeerList: []daemon.DetailPeer{{Addr: "127.0.0.1:54681", Client: "aria2 1.37.0", Progress: 100, Seeder: true}},
		Trackers: [][]string{{"http://a/announce", "http://b/announce"}, {"udp://c/announce"}}}
	code, out, errOut := run(t, Show, "", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, want := range []string{"127.0.0.1:54681  aria2 1.37.0  100%", "trackers  http://a/announce", "udp://c/announce"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	code, out, errOut = run(t, Show, "", "--json", "1")
	if code != 0 || !strings.Contains(out, `"peer_list"`) || !strings.Contains(out, `"trackers"`) {
		t.Fatalf("exit %d, stdout %q: %s", code, out, errOut)
	}
}
