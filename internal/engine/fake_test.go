package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/aria2"
	"github.com/coder/websocket"
)

// fakeAria2 answers JSON-RPC with whatever reply returns: a fragment such
// as `"result":"OK"` or `"error":{...}`, or "" to never answer.
type fakeAria2 struct {
	mu    sync.Mutex
	calls []string
	args  [][]json.RawMessage
}

func startFake(t *testing.T, reply func(method string, n int) string) (*fakeAria2, Engine) {
	t.Helper()
	f := &fakeAria2{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var req struct {
				ID     string
				Method string
				Params []json.RawMessage
			}
			json.Unmarshal(b, &req)
			f.mu.Lock()
			f.calls = append(f.calls, req.Method)
			f.args = append(f.args, req.Params)
			n := f.countLocked(req.Method)
			f.mu.Unlock()
			if frag := reply(req.Method, n); frag != "" {
				c.Write(r.Context(), websocket.MessageText, []byte(`{"jsonrpc":"2.0","id":"`+req.ID+`",`+frag+`}`))
			}
		}
	}))
	t.Cleanup(srv.Close)
	e := NewAria2Attach("ws"+strings.TrimPrefix(srv.URL, "http")+"/jsonrpc", "")
	if err := e.Start(ctxT(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	return f, e
}

func (f *fakeAria2) countLocked(method string) int {
	n := 0
	for _, c := range f.calls {
		if c == method {
			n++
		}
	}
	return n
}

func (f *fakeAria2) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.countLocked(method)
}

// paramsOf returns the params of the nth (1-based) call to method.
func (f *fakeAria2) paramsOf(method string, n int) []json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.calls {
		if c == method {
			if n--; n == 0 {
				return f.args[i]
			}
		}
	}
	return nil
}

func TestChangeURICompletesDuringPause(t *testing.T) {
	f, e := startFake(t, func(m string, n int) string {
		switch {
		case m == "aria2.tellStatus" && n == 1:
			return `"result":{"status":"active","dir":"/d","files":[]}`
		case m == "aria2.tellStatus":
			return `"result":{"status":"complete"}`
		}
		return `"result":"OK"`
	})
	start := time.Now()
	_, _, err := e.ChangeURI(context.Background(), "abc", "http://h/f", nil)
	if !errors.Is(err, ErrAlreadyComplete) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	if f.count("aria2.unpause") != 0 || f.count("aria2.changeUri") != 0 {
		t.Fatal("touched a finished download")
	}
}

func TestChangeURIUnpausesAfterWaitTimeout(t *testing.T) {
	f, e := startFake(t, func(m string, n int) string {
		if m == "aria2.tellStatus" {
			return `"result":{"status":"active","dir":"/d","files":[]}` // the pause never lands
		}
		return `"result":"OK"`
	})
	if _, _, err := e.ChangeURI(ctxT(t, 500*time.Millisecond), "abc", "http://h/f", nil); err == nil {
		t.Fatal("want a timeout")
	}
	if f.count("aria2.unpause") != 1 {
		t.Fatal("a download we paused was left paused")
	}
}

func readdFake(t *testing.T, add func(n int) string) (*fakeAria2, Engine) {
	return startFake(t, func(m string, n int) string {
		switch m {
		case "aria2.tellStatus":
			return `"result":{"status":"error","dir":"/d","files":[{"path":"/d/f","uris":[]}]}`
		case "aria2.getOption", "aria2.getGlobalOption":
			return `"result":{}`
		case "aria2.addUri":
			return add(n)
		}
		return `"result":"OK"`
	})
}

// Only an aria2 refusal may trigger the new-gid fallback: after a lost or
// garbled reply the first add may have gone through.
func TestReaddNoSecondAddUnlessRefused(t *testing.T) {
	for name, reply := range map[string]string{"timeout": "", "garbled": `"result":123`} {
		t.Run(name, func(t *testing.T) {
			f, e := readdFake(t, func(int) string { return reply })
			if _, _, err := e.ChangeURI(ctxT(t, time.Second), "abc", "http://h/f", nil); err == nil {
				t.Fatal("want an error")
			}
			if n := f.count("aria2.addUri"); n != 1 {
				t.Fatalf("addUri sent %d times", n)
			}
		})
	}
}

func TestReaddFallsBackOnRefusal(t *testing.T) {
	f, e := readdFake(t, func(n int) string {
		if n == 1 {
			return `"error":{"code":1,"message":"GID abc is not unique"}`
		}
		return `"result":"def"`
	})
	ref, _, err := e.ChangeURI(ctxT(t, 5*time.Second), "abc", "http://h/f", nil)
	if err != nil || ref != "def" {
		t.Fatalf("ref %q err %v", ref, err)
	}
	var opts map[string]string
	json.Unmarshal(f.paramsOf("aria2.addUri", 2)[1], &opts)
	if _, has := opts["gid"]; has || opts["out"] != "f" || opts["dir"] != "/d" || opts["allow-overwrite"] != "false" {
		t.Fatalf("fallback options %v", opts)
	}
}

func TestChangeURIOnTorrent(t *testing.T) {
	_, e := startFake(t, func(string, int) string {
		return `"result":{"status":"active","bittorrent":{"info":{"name":"x"}}}`
	})
	if _, _, err := e.ChangeURI(ctxT(t, 5*time.Second), "abc", "http://h/f", nil); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("got %v", err)
	}
}

func TestAddRejectsUnparseableURI(t *testing.T) {
	e := NewAria2Attach("ws://127.0.0.1:1/jsonrpc", "")
	_, err := e.Add(ctxT(t, time.Second), AddRequest{URIs: []string{"http://u:secret@h/%zz"}})
	if err == nil || errors.Is(err, ErrNotRunning) || !strings.Contains(err.Error(), "not a valid URL") {
		t.Fatalf("want the URL check to reject it, got %v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("credentials in error: %v", err)
	}
}

func TestEmitCoalescesWhenFull(t *testing.T) {
	e := newAria2(nil, "", "")
	for range cap(e.events) {
		e.emit(EngineEvent{Ref: "a", Kind: KindStart})
	}
	e.emit(EngineEvent{Ref: "b", Kind: KindComplete}) // must not block
	e.emit(EngineEvent{Ref: "c", Kind: KindComplete})
	if !e.pendingResync {
		t.Fatal("dropped events must leave a resync pending")
	}
	<-e.events
	<-e.events
	e.emit(EngineEvent{Ref: "d", Kind: KindStart})
	var tail []EngineEvent
	for len(e.events) > 0 {
		tail = append(tail, <-e.events)
	}
	n := len(tail)
	if tail[n-2].Kind != KindResync || tail[n-1].Ref != "d" || e.pendingResync {
		t.Fatalf("want one resync then d once there is room, got %+v %+v", tail[n-2], tail[n-1])
	}
}

func TestStartAfterShutdown(t *testing.T) {
	e := NewAria2Attach("ws://127.0.0.1:1/jsonrpc", "")
	e.Shutdown(context.Background())
	if err := e.Start(ctxT(t, time.Second)); err == nil {
		t.Fatal("Start after Shutdown must fail")
	}
}

func TestNameFallback(t *testing.T) {
	for _, u := range []string{"http://h/", "http://h"} {
		var raw aria2.Status
		in := `{"gid":"g","status":"error","files":[{"path":"","uris":[{"uri":"` + u + `"}]}]}`
		if err := json.Unmarshal([]byte(in), &raw); err != nil {
			t.Fatal(err)
		}
		if got := toStatus(&raw).Name; got != "download" {
			t.Fatalf("%s: name %q", u, got)
		}
	}
}

func TestAddGIDAndFallback(t *testing.T) {
	f, e := startFake(t, func(m string, n int) string {
		if m == "aria2.addUri" && n == 1 {
			return `"error":{"code":1,"message":"GID 00000000000000aa is not unique."}`
		}
		return `"result":"00000000000000bb"`
	})
	ref, err := e.Add(context.Background(), AddRequest{URIs: []string{"http://h/f"}, GID: "00000000000000aa"})
	if err != nil || ref != "00000000000000bb" {
		t.Fatalf("ref %q err %v", ref, err)
	}
	if n := f.count("aria2.addUri"); n != 2 {
		t.Fatalf("addUri calls %d, want 2", n)
	}
	var first, second map[string]string
	json.Unmarshal(f.paramsOf("aria2.addUri", 1)[1], &first)
	json.Unmarshal(f.paramsOf("aria2.addUri", 2)[1], &second)
	if first["gid"] != "00000000000000aa" {
		t.Fatalf("first add options %v", first)
	}
	if first["allow-overwrite"] != "false" {
		t.Fatalf("allow-overwrite not pinned to false: %v", first)
	}
	if _, ok := second["gid"]; ok {
		t.Fatalf("fallback kept the refused gid: %v", second)
	}
}

func seedOptFake(t *testing.T) (*fakeAria2, Engine) {
	return startFake(t, func(m string, n int) string {
		if m == "aria2.getOption" {
			return `"result":{"seed-ratio":"1.0","seed-time":"60"}`
		}
		return `"result":"OK"`
	})
}

func TestSetOptionsSendsOnlyChanges(t *testing.T) {
	f, e := seedOptFake(t)
	if err := e.SetOptions(ctxT(t, 2*time.Second), "g1", map[string]string{"seed-ratio": "1", "seed-time": "30"}); err != nil {
		t.Fatal(err)
	}
	if n := f.count("aria2.changeOption"); n != 1 {
		t.Fatalf("changeOption calls = %d, want 1", n)
	}
	p := f.paramsOf("aria2.changeOption", 1)
	if len(p) != 2 || string(p[0]) != `"g1"` || string(p[1]) != `{"seed-time":"30"}` {
		t.Fatalf("params = %s", p)
	}
}

func TestSetOptionsNoop(t *testing.T) {
	f, e := seedOptFake(t)
	ctx := ctxT(t, 2*time.Second)
	if err := e.SetOptions(ctx, "g1", map[string]string{"seed-ratio": "1.0"}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetOptions(ctx, "g1", map[string]string{"max-download-limit": ""}); err != nil {
		t.Fatal(err)
	}
	if n := f.count("aria2.changeOption"); n != 0 {
		t.Fatalf("changeOption calls = %d, want 0", n)
	}
}

func TestSetOptionsRejectsDisallowed(t *testing.T) {
	f, e := seedOptFake(t)
	err := e.SetOptions(ctxT(t, 2*time.Second), "g1", map[string]string{"dir": "/x", "on-download-complete": "sh"})
	if !errors.As(err, new(ErrInvalidOption)) {
		t.Fatalf("err = %v, want ErrInvalidOption", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == "aria2.getOption" || c == "aria2.changeOption" {
			t.Fatalf("rpc call %s made", c)
		}
	}
}

func TestDetailsPeersAndTrackers(t *testing.T) {
	status := func(st string) string {
		return `[[{"gid":"abc","status":"` + st + `","dir":"/d","files":[],"bittorrent":{"announceList":[["http://a/announce","http://b/announce"],["udp://c/announce"]]}}]]`
	}
	for _, st := range []string{"active", "paused"} {
		_, e := startFake(t, func(m string, n int) string {
			switch m {
			case "system.multicall":
				return `"result":` + status(st)
			case "aria2.getPeers":
				return `"result":[{"peerId":"A2%2D1%2D37%2D0%2D%8Fy%DA%3A%EE%5Em%00%C2%CE","ip":"127.0.0.1","port":"54681","bitfield":"ffff","seeder":"true","downloadSpeed":"0","uploadSpeed":"0","amChoking":"false"}]`
			}
			return `"result":"OK"`
		})
		d, err := e.Details(context.Background(), "abc")
		if err != nil {
			t.Fatal(err)
		}
		if want := [][]string{{"http://a/announce", "http://b/announce"}, {"udp://c/announce"}}; !reflect.DeepEqual(d.Trackers, want) {
			t.Fatalf("%s: trackers %v, want %v", st, d.Trackers, want)
		}
		if st == "paused" {
			if len(d.Peers) != 0 {
				t.Fatalf("paused torrent has peers %v", d.Peers)
			}
			continue
		}
		want := EnginePeer{IP: "127.0.0.1", Port: 54681, Seeder: true, PeerID: "A2%2D1%2D37%2D0%2D%8Fy%DA%3A%EE%5Em%00%C2%CE", Bitfield: "ffff"}
		if len(d.Peers) != 1 || d.Peers[0] != want {
			t.Fatalf("peers %+v, want %+v", d.Peers, want)
		}
	}
}

func TestAddAllowsPrioritizePiece(t *testing.T) {
	if err := checkOptions(map[string]string{"bt-prioritize-piece": "head,tail"}); err != nil {
		t.Fatal(err)
	}
	f, e := startFake(t, func(string, int) string { return `"result":"00000000000000cc"` })
	if _, err := e.Add(context.Background(), AddRequest{URIs: []string{"http://h/f"}, Options: map[string]string{"bt-prioritize-piece": "head,tail"}}); err != nil {
		t.Fatal(err)
	}
	var opts map[string]string
	json.Unmarshal(f.paramsOf("aria2.addUri", 1)[1], &opts)
	if opts["bt-prioritize-piece"] != "head,tail" {
		t.Fatalf("add options %v", opts)
	}
}
