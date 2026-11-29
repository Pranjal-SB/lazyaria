package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Through the laria link (what os.Executable can return on macOS), the
// link survives and the binary it points to is replaced.
func TestInstallThroughSymlink(t *testing.T) {
	exe := installed(t)
	link := filepath.Join(filepath.Dir(exe), "laria")
	if err := os.Symlink("lazyaria", link); err != nil {
		t.Fatal(err)
	}
	r := newRelease(t, "0.2.0", versionScript("0.2.0"))
	if err := r.client().Install(context.Background(), "0.2.0", link); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(link); err != nil || to != "lazyaria" {
		t.Fatalf("link is %q, %v", to, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != versionScript("0.2.0") {
		t.Errorf("binary is %q", b)
	}
	if b, _ := os.ReadFile(OldPath(exe)); string(b) != versionScript("0.1.0") {
		t.Errorf("old is %q", b)
	}
}

type entry struct {
	name, body, link string
	typ              byte
}

func archiveOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o755, Typeflag: e.typ, Linkname: e.link}
		if e.typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(e.body))
	}
	tw.Close()
	zw.Close()
	return b.Bytes()
}

func TestExtract(t *testing.T) {
	reg := func(name, body string) entry { return entry{name: name, body: body, typ: tar.TypeReg} }
	for _, tc := range []struct {
		name    string
		entries []entry
		want    string // "" means an error
	}{
		// .goreleaser.yaml archives LICENSE, NOTICE and README.md beside the
		// binary, at the top level, with no wrapping folder.
		{"goreleaser layout", []entry{reg("LICENSE", "l"), reg("NOTICE", "n"), reg("README.md", "r"), reg("lazyaria", "bin")}, "bin"},
		{"binary first", []entry{reg("lazyaria", "bin"), reg("LICENSE", "l")}, "bin"},
		{"dot slash", []entry{reg("./lazyaria", "bin")}, "bin"},
		{"symlink", []entry{{name: "lazyaria", link: "/etc/passwd", typ: tar.TypeSymlink}}, ""},
		{"hardlink", []entry{reg("README.md", "r"), {name: "lazyaria", link: "README.md", typ: tar.TypeLink}}, ""},
		{"in a folder", []entry{reg("lazyaria_linux_amd64/lazyaria", "bin")}, ""},
		{"symlink then binary", []entry{{name: "lazyaria", link: "x", typ: tar.TypeSymlink}, reg("lazyaria", "bin")}, "bin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := extractFile(archiveOf(t, tc.entries...), "lazyaria", &out)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("extracted %q, want an error", out.String())
				}
				return
			}
			if err != nil || out.String() != tc.want {
				t.Fatalf("got %q, %v; want %q", out.String(), err, tc.want)
			}
		})
	}
}

func TestAllowedBase(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://example.com/releases": true,
		"http://127.0.0.1:8080":        true,
		"http://localhost:1/x":         true,
		"http://[::1]:9":               true,
		"http://example.com/releases":  false,
		"http://10.0.0.1":              false,
		"ftp://localhost":              false,
		"file:///tmp/x":                false,
		"not a url":                    false,
	} {
		if got := allowedBase(raw); got != want {
			t.Errorf("allowedBase(%q) = %v, want %v", raw, got, want)
		}
	}
	t.Setenv(BaseEnv, "http://example.com")
	if c := New(); c.Base != defaultBase || c.API != defaultAPI {
		t.Errorf("a plain-http override was used: %+v", c)
	}
	t.Setenv(BaseEnv, "http://127.0.0.1:9/")
	if c := New(); c.Base != "http://127.0.0.1:9" || c.API != "" {
		t.Errorf("a loopback override was ignored: %+v", c)
	}
}

func TestNoDowngrade(t *testing.T) {
	req := func(u string) *http.Request { r, _ := http.NewRequest(http.MethodGet, u, nil); return r }
	if err := noDowngrade(req("http://cdn.example/a"), []*http.Request{req("https://github.com/x")}); err == nil {
		t.Error("an HTTPS to HTTP redirect was followed")
	}
	if err := noDowngrade(req("https://cdn.example/a"), []*http.Request{req("https://github.com/x")}); err != nil {
		t.Errorf("an HTTPS redirect was refused: %v", err)
	}
	if err := noDowngrade(req("http://127.0.0.1/b"), []*http.Request{req("http://127.0.0.1/a")}); err != nil {
		t.Errorf("an HTTP to HTTP redirect on a test server was refused: %v", err)
	}
	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = req("https://github.com/x")
	}
	if err := noDowngrade(req("https://github.com/y"), via); err == nil {
		t.Error("a redirect loop was followed")
	}
	// The download client itself refuses the downgrade.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("x")) }))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, plain.URL, http.StatusFound) }))
	defer srv.Close()
	hc := srv.Client()
	hc.CheckRedirect = noDowngrade
	c := &Client{HTTP: hc, Base: srv.URL}
	if _, err := c.get(context.Background(), srv.URL+"/a", 10); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("get followed a downgrade: %v", err)
	}
}
