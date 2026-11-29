//go:build e2e && linux

package e2e

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

const secretCookie = "sid=SECRET-COOKIE-4d1f"

// cookieServer serves data at /f.bin to a request that sends the cookie and
// answers 403 to any other.
func cookieServer(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/f.bin", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != secretCookie {
			http.Error(w, "no cookie", http.StatusForbidden)
			return
		}
		http.ServeContent(w, r, "f.bin", time.Time{}, bytes.NewReader(data))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// captureClient starts the daemon and connects with the capture role.
func (e *env) captureClient() *ipc.Client {
	e.t.Helper()
	e.ok("status")
	c := e.dial()
	c.Role = ipc.RoleCapture
	if _, _, err := c.Hello(context.Background(), false); err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) capture(c *ipc.Client, srv *httptest.Server, size int) daemon.CaptureResult {
	e.t.Helper()
	res, err := c.CaptureAdd(context.Background(), daemon.CaptureParams{
		URL: srv.URL + "/f.bin", Cookie: secretCookie, NameHint: "f.bin", Size: int64(size), Browser: "chromium"})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func TestCaptureEndToEnd(t *testing.T) {
	t.Parallel()
	data := payload(256<<10, 0x61)
	srv := cookieServer(t, data)
	e := newEnv(t, fastPoll)
	c := e.captureClient()
	res := e.capture(c, srv, len(data))
	if res.Outcome != daemon.OutcomeStarted || res.Item.Token == "" {
		t.Fatalf("result %+v", res)
	}
	var j *store.Job
	waitFor(t, time.Minute, "the capture to finish", func() bool {
		for _, x := range e.jobs() {
			if x.Num == res.Item.Num {
				j = x
			}
		}
		return j != nil && (j.State == store.Done || j.State == store.Error)
	})
	if j.State != store.Done {
		t.Fatalf("job ended %s (%s)", j.State, deref(j.ErrorMsg))
	}
	checkFile(t, j, data)
	if _, has := j.Options["header"]; has {
		t.Fatalf("a finished job still has options %v", j.Options)
	}
}

// After the job is done and the daemon has stopped, the cookie is nowhere
// under the state, data and runtime dirs: not in the database, its WAL, the
// log or aria2's files.
func TestCaptureLeavesNoCookie(t *testing.T) {
	t.Parallel()
	data := payload(256<<10, 0x62)
	srv := cookieServer(t, data)
	e := newEnv(t, fastPoll)
	c := e.captureClient()
	res := e.capture(c, srv, len(data))
	waitFor(t, time.Minute, "the capture to finish", func() bool {
		for _, x := range e.jobs() {
			if x.Num == res.Item.Num && x.State == store.Done {
				return true
			}
		}
		return false
	})
	pid := e.status().PID
	syscall.Kill(pid, syscall.SIGTERM)
	waitFor(t, 30*time.Second, "the daemon to exit", func() bool { return !alive(pid) })
	waitFor(t, 10*time.Second, "its processes to exit", func() bool { return len(e.procs()) == 0 })

	noCookieAnywhere(t, e)
}

func TestCaptureRoleOverRealSocket(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	c := e.captureClient()
	_, err := c.Add(context.Background(), daemon.AddParams{URIs: []string{"http://127.0.0.1:1/x"}})
	if !errors.Is(err, ipc.ErrForbidden) {
		t.Fatalf("jobs.add on a capture connection: %v", err)
	}
	if err := c.ConfigSet(context.Background(), "downloads.dir", "/tmp"); !errors.Is(err, ipc.ErrForbidden) {
		t.Fatalf("config.set on a capture connection: %v", err)
	}
	plain := e.dial()
	if _, err := plain.CaptureStatus(context.Background(), nil); !errors.Is(err, ipc.ErrForbidden) {
		t.Fatalf("capture.status on a plain connection: %v", err)
	}
}

// noCookieAnywhere fails if the cookie is in any file under the state, data
// and runtime dirs.
func noCookieAnywhere(t *testing.T, e *env) {
	t.Helper()
	for _, root := range []string{e.root, e.rt} {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("SECRET-COOKIE-4d1f")) {
				t.Errorf("%s holds the cookie", p)
			}
			return nil
		})
	}
}

// stallServer accepts a download of f.bin and never sends a byte of it, so
// the job stays unfinished.
func stallServer(t *testing.T) *httptest.Server {
	t.Helper()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1048576")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-done:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(done); srv.Close() })
	return srv
}

func stopDaemon(t *testing.T, e *env) {
	t.Helper()
	pid := e.status().PID
	syscall.Kill(pid, syscall.SIGTERM)
	waitFor(t, 30*time.Second, "the daemon to exit", func() bool { return !alive(pid) })
	waitFor(t, 10*time.Second, "its processes to exit", func() bool { return len(e.procs()) == 0 })
}

// A capture the browser undoes leaves no cookie behind.
func TestCaptureUndoLeavesNoCookie(t *testing.T) {
	t.Parallel()
	srv := stallServer(t)
	e := newEnv(t, fastPoll)
	c := e.captureClient()
	res := e.capture(c, srv, 1<<20)
	if err := c.CaptureUndo(context.Background(), res.Item.Token); err != nil {
		t.Fatal(err)
	}
	stopDaemon(t, e)
	noCookieAnywhere(t, e)
}

// A plain remove with no undo window leaves no cookie behind either.
func TestRemoveWithoutUndoLeavesNoCookie(t *testing.T) {
	t.Parallel()
	srv := stallServer(t)
	e := newEnv(t, fastPoll)
	c := e.captureClient()
	res := e.capture(c, srv, 1<<20)
	plain := e.dial()
	ctx := context.Background()
	if err := plain.ConfigSet(ctx, "remove.undo_seconds", "0"); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, x := range e.jobs() {
		if x.Num == res.Item.Num {
			id = x.ID
		}
	}
	if _, _, err := plain.Remove(ctx, []string{id}, false); err != nil {
		t.Fatal(err)
	}
	stopDaemon(t, e)
	noCookieAnywhere(t, e)
}
