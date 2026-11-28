//go:build e2e && linux

package e2e

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
	"github.com/Pranjal-SB/lazyaria/internal/update"
)

// buildRelease builds lazyaria as the release does, at version v.
func buildRelease(t *testing.T, dir, v string) string {
	t.Helper()
	out := filepath.Join(dir, "lazyaria-"+v)
	pkg := "github.com/Pranjal-SB/lazyaria/internal/buildinfo"
	build := exec.Command("go", "build", "-tags", "e2ecrash", "-ldflags",
		"-X "+pkg+".Version="+v+" -X "+pkg+".Source=release", "-o", out, ".")
	build.Dir = ".."
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build lazyaria %s: %v\n%s", v, err, b)
	}
	return out
}

// fakeReleases serves GitHub's release layout for the versions built:
// /latest redirects to the tag of the current one.
func fakeReleases(t *testing.T, bins map[string]string) (*httptest.Server, *atomic.Value) {
	t.Helper()
	assets := map[string][]byte{}
	for v, path := range bins {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		tw.WriteHeader(&tar.Header{Name: "lazyaria", Mode: 0o755, Size: int64(len(b)), Typeflag: tar.TypeReg})
		tw.Write(b)
		tw.Close()
		zw.Close()
		assets[v] = buf.Bytes()
	}
	var current atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := current.Load().(string)
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/releases/tag/v"+cur, http.StatusFound)
			return
		}
		for v, a := range assets {
			switch r.URL.Path {
			case "/download/v" + v + "/" + update.Asset():
				w.Write(a)
				return
			case "/download/v" + v + "/checksums.txt":
				fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(a), update.Asset())
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &current
}

// runWith runs the lazyaria at exe, not the shared test build.
func (e *env) runWith(exe string, args ...string) (string, int) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, exe, args...)
	c.Env = e.vars
	out, err := c.CombinedOutput()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(out), ee.ExitCode()
	} else if err != nil {
		e.t.Fatalf("%s %v: %v", exe, args, err)
	}
	return string(out), 0
}

func (e *env) statusWith(exe string) (version string, st ipc.Status) {
	e.t.Helper()
	out, code := e.runWith(exe, "status", "--json")
	var doc struct {
		DaemonVersion string `json:"daemon_version"`
		ipc.Status
	}
	if code != 0 || json.Unmarshal([]byte(out), &doc) != nil {
		e.t.Fatalf("status exited %d: %s", code, out)
	}
	return doc.DaemonVersion, doc.Status
}

func (e *env) jobWith(exe, id string) *store.Job {
	e.t.Helper()
	out, _ := e.runWith(exe, "list", "--all", "--json")
	var doc struct {
		Jobs []*store.Job `json:"jobs"`
	}
	json.Unmarshal([]byte(out), &doc)
	for _, j := range doc.Jobs {
		if j.ID == id {
			return j
		}
	}
	e.t.Fatalf("job %s not listed: %s", id, out)
	return nil
}

// TestSelfUpdate: a copy installed by the install script finds a new
// release, waits while a download runs, then installs it and switches the
// daemon over in place (same pid, same aria2c). Then `lazyaria update`
// installs the next release while a download runs, and that download
// carries on to the end.
func TestSelfUpdate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bins := map[string]string{}
	for _, v := range []string{"0.1.0", "0.2.0", "0.3.0"} {
		bins[v] = buildRelease(t, dir, v)
	}
	rel, current := fakeReleases(t, bins)
	current.Store("0.2.0")

	e := newEnv(t, "[daemon]\nmode = \"always\"\n")
	e.vars = append(e.vars, update.BaseEnv+"="+rel.URL, "LAZYARIA_E2E_UPDATE_TICK=300ms")
	exe := filepath.Join(e.root, "bin", "lazyaria")
	os.MkdirAll(filepath.Dir(exe), 0o700)
	old, _ := os.ReadFile(bins["0.1.0"])
	if err := os.WriteFile(exe, old, 0o755); err != nil {
		t.Fatal(err)
	}
	receipt := filepath.Join(e.root, "data", "lazyaria", "install.json")
	os.MkdirAll(filepath.Dir(receipt), 0o700)
	os.WriteFile(receipt, fmt.Appendf(nil, `{"source": "script", "path": %q, "version": "0.1.0"}`, exe), 0o644)

	files := map[string][]byte{"a.bin": payload(1500<<10, 0x31), "b.bin": payload(1500<<10, 0x32)}
	srv := testutil.NewFaultServer(t, files)
	addOne := func(name string) string {
		out, code := e.runWith(exe, "add", srv.URL(name, testutil.ModeSlow))
		f := strings.Fields(out)
		if code != 0 || len(f) < 2 || f[0] != "added" {
			t.Fatalf("add %s exited %d: %s", name, code, out)
		}
		out, _ = e.runWith(exe, "show", "--json", f[1])
		var doc struct {
			Job store.Job `json:"job"`
		}
		if json.Unmarshal([]byte(out), &doc) != nil || doc.Job.ID == "" {
			t.Fatalf("show %s: %s", f[1], out)
		}
		return doc.Job.ID
	}
	checkFile := func(name string) {
		got, err := os.ReadFile(filepath.Join(e.dl, name))
		if err != nil || sha(got) != sha(files[name]) {
			t.Errorf("%s is not the file served (err %v)", name, err)
		}
	}

	// 1. The daemon finds 0.2.0 but does not touch a running download.
	a := addOne("a.bin")
	_, st := e.statusWith(exe)
	pid, ariaPID := st.PID, aria2Child(st.PID)
	waitFor(t, 20*time.Second, "the update check", func() bool {
		_, st := e.statusWith(exe)
		return st.Update.Available && st.Update.Latest == "0.2.0"
	})
	if j := e.jobWith(exe, a); j.State != store.Active && j.State != store.Queued {
		t.Fatalf("download is %s while the update waits; the test needs it running", j.State)
	}
	if out, _ := e.runWith(exe, "version"); !strings.HasPrefix(out, "lazyaria 0.1.0") || !strings.Contains(out, "0.2.0 is available") {
		t.Fatalf("installed while downloading, or no notice: %q", out)
	}

	// 2. Once it is idle, it installs and switches over in place.
	e.waitStateWith(exe, a, store.Done)
	checkFile("a.bin")
	waitFor(t, 30*time.Second, "the daemon on 0.2.0", func() bool { v, _ := e.statusWith(exe); return v == "0.2.0" })
	_, st = e.statusWith(exe)
	if st.PID != pid || aria2Child(pid) != ariaPID || st.Update.Installed != "0.2.0" {
		t.Fatalf("after the update: pid %d (was %d), aria2c %d (was %d), installed %q", st.PID, pid, aria2Child(pid), ariaPID, st.Update.Installed)
	}
	if b, _ := os.ReadFile(update.OldPath(exe)); !bytes.Equal(b, old) {
		t.Error("the old binary was not kept")
	}
	if b, _ := os.ReadFile(receipt); !strings.Contains(string(b), `"version":"0.2.0"`) {
		t.Errorf("receipt not updated: %s", b)
	}

	// 3. `lazyaria update` installs 0.3.0 at once; a running download goes on.
	current.Store("0.3.0")
	b := addOne("b.bin")
	waitFor(t, 20*time.Second, "b.bin to start", func() bool { return e.jobWith(exe, b).State == store.Active })
	time.Sleep(time.Second) // well into the transfer, which takes several seconds
	out, code := e.runWith(exe, "update")
	if code != 0 || !strings.Contains(out, "Updated lazyaria 0.2.0 to 0.3.0") || !strings.Contains(out, "The daemon now runs it") {
		t.Fatalf("update exited %d:\n%s", code, out)
	}
	v, st := e.statusWith(exe)
	if v != "0.3.0" || st.PID != pid || aria2Child(pid) != ariaPID {
		t.Fatalf("after lazyaria update: version %s, pid %d (was %d), aria2c %d (was %d)", v, st.PID, pid, aria2Child(pid), ariaPID)
	}
	if j := e.jobWith(exe, b); j.State != store.Active {
		t.Fatalf("the download is %s right after the update, want still active", j.State)
	}
	e.waitStateWith(exe, b, store.Done)
	checkFile("b.bin")
}

func (e *env) waitStateWith(exe, id string, s store.State) {
	e.t.Helper()
	waitFor(e.t, 60*time.Second, fmt.Sprintf("job %s to be %s", id, s), func() bool { return e.jobWith(exe, id).State == s })
}
