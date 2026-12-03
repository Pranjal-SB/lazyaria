package engine

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/aria2"
)

// Details asks aria2 for the piece map; the light status poll does not.
func TestDetailsBitfield(t *testing.T) {
	f, e := startFake(t, func(m string, n int) string {
		if m == "system.multicall" {
			return `"result":[[{"gid":"abc","status":"paused","dir":"/d","bitfield":"f0","numPieces":"8","files":[]}]]`
		}
		return `"result":"OK"`
	})
	d, err := e.Details(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if d.Bitfield != "f0" || d.Pieces != 8 {
		t.Fatalf("bitfield %q pieces %d, want f0 and 8", d.Bitfield, d.Pieces)
	}
	if args := string(f.paramsOf("system.multicall", 1)[0]); !strings.Contains(args, `"bitfield"`) || !strings.Contains(args, `"numPieces"`) {
		t.Fatalf("details did not ask for the piece map: %s", args)
	}
	if slices.Contains(aria2.StatusKeys, "bitfield") || slices.Contains(aria2.StatusKeys, "numPieces") {
		t.Fatal("the status poll asks for the piece map")
	}
}

func TestCleanMessage(t *testing.T) {
	for in, want := range map[string]string{
		"CUID#11 - Name resolution for example.invalid failed:Name or service not known": "Name resolution for example.invalid failed:Name or service not known",
		"CUID#7 - ":         "",
		"No URI available.": "No URI available.",
		"see CUID#3 - here": "see CUID#3 - here",
	} {
		if got := cleanMessage(in); got != want {
			t.Errorf("cleanMessage(%q) = %q, want %q", in, got, want)
		}
	}
}

// A paused torrent has no peers, but its tracker list is there.
func TestDetailsTrackersReal(t *testing.T) {
	e, dir := startEngine(t)
	announce := "http://127.0.0.1:1/announce"
	ref := add(t, e, AddRequest{Torrent: makeTorrent(announce, "t.bin", []byte("hello")), Dir: dir, Paused: true})
	d, err := e.Details(ctxT(t, 5*time.Second), ref)
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{announce}}; !reflect.DeepEqual(d.Trackers, want) {
		t.Fatalf("trackers %v, want %v", d.Trackers, want)
	}
}
