package engine

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/testutil"
)

func TestChangeURIOnPaused(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	fs := testutil.NewFaultServer(t, map[string][]byte{"old.bin": data, "new.bin": data})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("old.bin", testutil.ModeSlow)}})
	waitStatus(t, e, ref, 5*time.Second, func(s EngineStatus) bool { return s.Done > 0 })
	if err := e.Pause(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, e, ref, 5*time.Second, func(s EngineStatus) bool { return s.State == "paused" })

	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("new.bin", testutil.ModeOK), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != ref {
		t.Fatalf("ref changed: %s -> %s", ref, got)
	}
	if st := status(t, e, ref); st.State != "paused" {
		t.Fatalf("a user-paused job must stay paused after refresh, got %s", st.State)
	}
	if _, err := e.Resume(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, e, ref, KindComplete, 20*time.Second)
	checkSHA(t, status(t, e, ref).Path)
	if fs.Hits("new.bin") == 0 {
		t.Fatal("new uri was never fetched")
	}
}

// A paused download that has already started must survive a refresh: a
// plain changeUri makes aria2 open connections for it while its file is
// closed, and a few seconds later it fails with error 17 (Write disk cache
// flush failure).
func TestChangeURIOnStartedPausedStaysPaused(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	big := testutil.RandBytes(200 << 20) // several segments; a small file does not show it
	fs := testutil.NewFaultServer(t, map[string][]byte{"old.bin": big, "new.bin": big})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("old.bin", testutil.ModeOK)}, Options: map[string]string{"max-download-limit": "3M"}})
	waitStatus(t, e, ref, 15*time.Second, func(s EngineStatus) bool { return s.Done > 12<<20 })
	if err := e.Pause(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	paused := waitStatus(t, e, ref, 5*time.Second, func(s EngineStatus) bool { return s.State == "paused" })
	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("new.bin", testutil.ModeOK), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != ref {
		t.Fatalf("ref changed: %s -> %s", ref, got)
	}
	served := fs.Served("new.bin")
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if st := status(t, e, ref); st.State != "paused" {
			t.Fatalf("refreshed paused download is %s (%d %s), want it still paused", st.State, st.ErrorCode, st.ErrorMsg)
		}
	}
	if fs.Served("new.bin") != served {
		t.Fatal("a paused download fetched from the new link")
	}
	// Still at 3M/s, a start-over could not be back at the paused count by
	// the time aria2 knows the size again. Bytes served cannot show this:
	// under load aria2 re-requests overlapping ranges.
	if _, err := e.Resume(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	back := waitStatus(t, e, ref, 10*time.Second, func(s EngineStatus) bool { return s.Total > 0 })
	if back.Done < paused.Done || back.Path != paused.Path {
		t.Fatalf("after resume: %d bytes at %s, paused with %d at %s; the download started over",
			back.Done, back.Path, paused.Done, paused.Path)
	}
	rawCall(t, e, "aria2.changeOption", nil, string(ref), map[string]string{"max-download-limit": "0"})
	st := waitStatus(t, e, ref, 30*time.Second, func(s EngineStatus) bool { return s.State == "complete" || s.State == "error" })
	if st.State != "complete" {
		t.Fatalf("after resume: %s (%d %s)", st.State, st.ErrorCode, st.ErrorMsg)
	}
	if b, err := os.ReadFile(st.Path); err != nil || !bytes.Equal(b, big) {
		t.Fatalf("payload differs after refresh and resume (%v)", err)
	}
}

func TestChangeURIOnActive(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	fs := testutil.NewFaultServer(t, map[string][]byte{"old.bin": data, "new.bin": data})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("old.bin", testutil.ModeSlow)}})
	waitStatus(t, e, ref, 5*time.Second, func(s EngineStatus) bool { return s.Done > 0 })
	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("new.bin", testutil.ModeOK), nil)
	if err != nil || got != ref {
		t.Fatalf("ref %s err %v", got, err)
	}
	waitEvent(t, e, ref, KindComplete, 20*time.Second)
	checkSHA(t, status(t, e, ref).Path)
	if fs.Hits("new.bin") == 0 {
		t.Fatal("new uri was never fetched")
	}
}

func TestReaddKeepsGID(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	fs := testutil.NewFaultServer(t, map[string][]byte{"g.bin": data})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("g.bin", testutil.Mode403)}})
	waitEvent(t, e, ref, KindError, 10*time.Second)
	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("g.bin", testutil.ModeOK), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != ref {
		t.Fatalf("re-add changed the ref: %s -> %s", ref, got)
	}
	// A download that was not running comes back held.
	if _, err := e.Resume(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, e, ref, KindComplete, 20*time.Second)
	checkSHA(t, status(t, e, ref).Path)
}

func TestChangeURIOnError(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	fs := testutil.NewFaultServer(t, map[string][]byte{"e.bin": data, "fresh.bin": data})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("e.bin", testutil.ModeSlow)}})
	// Get past the expire limit, then pause so the next request is a new one.
	waitStatus(t, e, ref, 10*time.Second, func(s EngineStatus) bool { return s.Done > 384<<10 })
	if err := e.Pause(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, e, ref, 5*time.Second, func(s EngineStatus) bool { return s.State == "paused" })
	fs.SetMode("e.bin", testutil.ModeExpire)
	if _, err := e.Resume(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, e, ref, KindError, 10*time.Second)
	st := status(t, e, ref)
	// aria2 reports "No URI available." rather than the 403 itself when a
	// resumed download fails, so only the code is checked here.
	if st.ErrorCode != 22 || st.Done == 0 {
		t.Fatalf("want a partial code-22 error, got %+v", st)
	}

	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("fresh.bin", testutil.ModeOK), nil)
	if err != nil {
		t.Fatal(err)
	}
	if held := status(t, e, got); held.State != "paused" {
		t.Fatalf("a download refreshed out of error must come back held, got %s", held.State)
	}
	if _, err := e.Resume(ctxT(t, 5*time.Second), got); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, e, got, KindComplete, 20*time.Second)
	end := status(t, e, got)
	if end.Path != st.Path {
		t.Fatalf("re-add wrote %s, want %s", end.Path, st.Path)
	}
	checkSHA(t, end.Path)
	checkResumed(t, fs, "fresh.bin", st.Done)
}

// TestChangeURIAfterQuickError refreshes a download that failed mid-stream
// without a pause, seconds after it started and so well inside
// auto-save-interval. The file is above aria2's 5 MiB
// no-file-allocation-limit, so it is preallocated to full length.
func TestChangeURIAfterQuickError(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	big := testutil.RandBytes(8 << 20)
	fs := testutil.NewFaultServer(t, map[string][]byte{"q.bin": big, "fresh.bin": big})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("q.bin", testutil.ModeSlow)}})
	waitStatus(t, e, ref, 10*time.Second, func(s EngineStatus) bool { return s.Done > 256<<10 })
	// The link expires and the open connection dies with it.
	fs.SetMode("q.bin", testutil.Mode403)
	fs.DropConnections()
	waitEvent(t, e, ref, KindError, 10*time.Second)
	st := status(t, e, ref)
	if st.Done == 0 {
		t.Fatalf("want a partial error, got %+v", st)
	}

	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("fresh.bin", testutil.ModeOK), nil)
	if err != nil {
		t.Fatal(err)
	}
	if held := status(t, e, got); held.State != "paused" {
		t.Fatalf("a download refreshed out of error must come back held, got %s", held.State)
	}
	if _, err := e.Resume(ctxT(t, 5*time.Second), got); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, e, got, KindComplete, 20*time.Second)
	end := status(t, e, got)
	if end.Path != st.Path {
		t.Fatalf("re-add wrote %s, want %s", end.Path, st.Path)
	}
	if testutil.SHA256File(t, end.Path) != testutil.SHA256File(t, writeTemp(t, big)) {
		t.Fatalf("sha mismatch for %s", end.Path)
	}
	checkResumed(t, fs, "fresh.bin", st.Done)
}

// checkResumed fails unless aria2 asked name for a range starting past zero
// but within the done bytes already on disk, which only a resume from the
// .aria2 control file does. Served byte counts cannot show this: aria2 first
// sends an unranged GET and drops it once the control file shows data on
// disk, and the server counts whatever it pushed into that socket before the
// close, which varies with timing. A restart cannot pass: its range starts
// are split points at least min-split-size apart, and aria2's minimum is 1 MiB.
func checkResumed(t *testing.T, fs *testutil.FaultServer, name string, done int64) {
	t.Helper()
	if done >= 1<<20 {
		t.Fatalf("%d bytes on disk; the check needs less than 1 MiB", done)
	}
	ranges := fs.Ranges(name)
	for _, r := range ranges {
		var start int64
		if _, err := fmt.Sscanf(r, "bytes=%d-", &start); err == nil && start > 0 && start <= done {
			return
		}
	}
	t.Fatalf("%s: no request resumed within the %d bytes on disk: restarted, not resumed; ranges %q", name, done, ranges)
}

// A paused download whose .aria2 control file is gone must not resume into
// its file: the file is preallocated to full size, so aria2 would take it
// as done and end complete with zeroes in it.
func TestChangeURIOnPausedWithoutControlFile(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	big := testutil.RandBytes(16 << 20) // above aria2's 5 MiB no-file-allocation-limit
	fs := testutil.NewFaultServer(t, map[string][]byte{"old.bin": big, "new.bin": big})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("old.bin", testutil.ModeOK)}, Options: map[string]string{"max-download-limit": "2M"}})
	waitStatus(t, e, ref, 15*time.Second, func(s EngineStatus) bool { return s.Done > 1<<20 })
	if err := e.Pause(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	paused := waitStatus(t, e, ref, 5*time.Second, func(s EngineStatus) bool { return s.State == "paused" })
	if err := os.Remove(paused.Path + ".aria2"); err != nil {
		t.Fatal(err)
	}
	_, old, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("new.bin", testutil.ModeOK), nil)
	if err != nil {
		t.Fatal(err)
	}
	if old != paused.Path {
		t.Fatalf("refresh reported %q as left behind, want %q", old, paused.Path)
	}
	rawCall(t, e, "aria2.changeOption", nil, string(ref), map[string]string{"max-download-limit": "0"})
	if _, err := e.Resume(ctxT(t, 5*time.Second), ref); err != nil {
		t.Fatal(err)
	}
	checkPayload(t, e, ref, big)
}

// checkPayload waits for ref to finish and fails unless it holds want.
func checkPayload(t *testing.T, e Engine, ref EngineRef, want []byte) {
	t.Helper()
	st := waitStatus(t, e, ref, 30*time.Second, func(s EngineStatus) bool { return s.State == "complete" || s.State == "error" })
	if st.State != "complete" {
		t.Fatalf("after resume: %s (%d %s)", st.State, st.ErrorCode, st.ErrorMsg)
	}
	if b, err := os.ReadFile(st.Path); err != nil || !bytes.Equal(b, want) {
		t.Fatalf("%s ended complete with the wrong bytes (%v)", st.Path, err)
	}
}

func headerOf(t *testing.T, e *aria2Engine, ref EngineRef) string {
	t.Helper()
	var o map[string]any
	rawCall(t, e, "aria2.getOption", &o, string(ref))
	return fmt.Sprint(o["header"])
}

// A refresh with new header, referer and user-agent replaces the kept ones
// instead of adding beside them, and "" deletes one.
func TestChangeURIReplacesHeader(t *testing.T) {
	t.Parallel()
	e, _ := startEngine(t)
	fs := testutil.NewFaultServer(t, map[string][]byte{"old.bin": data, "new.bin": data})
	ref := add(t, e, AddRequest{URIs: []string{fs.URL("old.bin", testutil.ModeSlow)}, Paused: true,
		Options: map[string]string{"header": "Cookie: a=1", "referer": "http://old.example/"}})
	got, _, err := e.ChangeURI(ctxT(t, 10*time.Second), ref, fs.URL("new.bin", testutil.ModeOK),
		map[string]string{"header": "Cookie: b=2", "user-agent": "UA/2"})
	if err != nil {
		t.Fatal(err)
	}
	var o map[string]any
	rawCall(t, e, "aria2.getOption", &o, string(got))
	if h := fmt.Sprint(o["header"]); strings.Contains(h, "a=1") || !strings.Contains(h, "b=2") || o["user-agent"] != "UA/2" || o["referer"] != "http://old.example/" {
		t.Fatalf("options after refresh: header %v ua %v referer %v", o["header"], o["user-agent"], o["referer"])
	}
	// Deleting the header on a running download goes the paused path and
	// leaves it running.
	if _, err := e.Resume(ctxT(t, 5*time.Second), got); err != nil {
		t.Fatal(err)
	}
	got, _, err = e.ChangeURI(ctxT(t, 10*time.Second), got, fs.URL("new.bin", testutil.ModeOK), map[string]string{"header": ""})
	if err != nil {
		t.Fatal(err)
	}
	if h := headerOf(t, e, got); strings.Contains(h, "b=2") {
		t.Fatalf("the deleted header is still set: %s", h)
	}
	waitEvent(t, e, got, KindComplete, 20*time.Second)
}
