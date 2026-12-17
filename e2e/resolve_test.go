//go:build e2e && linux

package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// videoSite serves a page that yt-dlp's generic extractor resolves to one
// plain file. Every request for the page carries a fresh token in the file
// link; file answers the file request for a token.
type videoSite struct {
	*httptest.Server
	pages atomic.Int32
}

func newVideoSite(t *testing.T, file func(w http.ResponseWriter, r *http.Request, token int)) *videoSite {
	t.Helper()
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		skipOrFail(t, "yt-dlp not found on PATH")
	}
	s := &videoSite{}
	mux := http.NewServeMux()
	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		token := int(s.pages.Add(1))
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><head><title>Clip</title></head><body><video><source src="http://%s/media/clip.mp4?t=%d" type="video/mp4"></video></body></html>`, r.Host, token)
	})
	mux.HandleFunc("/media/clip.mp4", func(w http.ResponseWriter, r *http.Request) {
		var token int
		fmt.Sscanf(r.URL.Query().Get("t"), "%d", &token)
		file(w, r, token)
	})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><head><title>Stream</title></head><body><video><source src="http://%s/media/live.m3u8" type="application/x-mpegURL"></video></body></html>`, r.Host)
	})
	mux.HandleFunc("/media/live.m3u8", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\nseg0.ts\n#EXT-X-ENDLIST\n")
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func TestResolveVideoPage(t *testing.T) {
	t.Parallel()
	data := payload(1<<20, 0x35)
	site := newVideoSite(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		http.ServeContent(w, r, "clip.mp4", time.Time{}, bytes.NewReader(data))
	})
	e := newEnv(t, fastPoll)
	ids := e.add("--video", site.URL+"/watch")
	if len(ids) != 1 {
		t.Fatalf("add returned %v", ids)
	}
	j := e.waitState(ids[0], 2*time.Minute, store.Done, store.Error)
	if j.State != store.Done {
		t.Fatalf("job ended %s (%s)", j.State, deref(j.ErrorMsg))
	}
	checkFile(t, j, data)
}

// The first file link answers 403, as an expired link does. The job fails,
// asks the page for a fresh link and finishes by itself.
func TestResolveRepairsExpiredLink(t *testing.T) {
	t.Parallel()
	data := payload(1<<20, 0x36)
	var expired atomic.Int32
	site := newVideoSite(t, func(w http.ResponseWriter, r *http.Request, token int) {
		if token == 1 {
			expired.Add(1)
			http.Error(w, "link expired", http.StatusForbidden)
			return
		}
		http.ServeContent(w, r, "clip.mp4", time.Time{}, bytes.NewReader(data))
	})
	e := newEnv(t, fastPoll)
	ids := e.add("--video", site.URL+"/watch")
	if len(ids) != 1 {
		t.Fatalf("add returned %v", ids)
	}
	j := e.waitState(ids[0], 2*time.Minute, store.Done)
	checkFile(t, j, data)
	if expired.Load() == 0 {
		t.Error("the expired link was never requested")
	}
	if n := site.pages.Load(); n < 2 {
		t.Errorf("the page was read %d times, want a second read for the fresh link", n)
	}
}

// A stream is not one plain file: add refuses it and creates no job.
func TestResolveStreamNeedsVideoModule(t *testing.T) {
	t.Parallel()
	site := newVideoSite(t, func(http.ResponseWriter, *http.Request, int) {})
	e := newEnv(t, fastPoll)
	out, errOut, code := e.run("add", "--video", site.URL+"/stream")
	if code == 0 {
		t.Fatalf("add exited 0\nstdout: %s\nstderr: %s", out, errOut)
	}
	if !strings.Contains(errOut, "this page needs the video module") {
		t.Fatalf("stderr %q does not say the page needs the video module", errOut)
	}
	if jobs := e.jobs(); len(jobs) != 0 {
		t.Fatalf("add created %d jobs", len(jobs))
	}
}
