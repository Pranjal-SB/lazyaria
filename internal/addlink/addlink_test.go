package addlink

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParams(t *testing.T) {
	tor := filepath.Join(t.TempDir(), "a.torrent")
	if err := os.WriteFile(tor, []byte("d4:infod4:name1:xee"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{tor, "file://" + tor} {
		p, err := Params(link)
		if err != nil || string(p.Torrent) != "d4:infod4:name1:xee" || p.URIs != nil {
			t.Fatalf("Params(%q) = %+v, %v; want the file's bytes", link, p, err)
		}
	}
	if p, err := Params("https://x.example/a.torrent"); err != nil || !slices.Equal(p.URIs, []string{"https://x.example/a.torrent"}) {
		t.Fatalf("a remote .torrent link gave %+v, %v", p, err)
	}
	if _, err := Params("/no/such.torrent"); err == nil || errors.Is(err, ErrNotLink) {
		t.Fatalf("a missing file gave %v", err)
	}
	if _, err := Params("hello"); !errors.Is(err, ErrNotLink) {
		t.Fatalf("plain text gave %v", err)
	}
	if p, err := Params("magnet:?xt=urn:btih:abc"); err != nil || len(p.URIs) != 1 {
		t.Fatalf("magnet gave %+v, %v", p, err)
	}
}

func TestParamsFileURL(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("d4:infod4:name1:xee"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	esc := func(p string) string { return (&url.URL{Path: p}).EscapedPath() }
	spaced, pct, bare := write("My File.torrent"), write("100%.torrent"), write("download")
	for _, link := range []string{
		"file://" + esc(spaced),
		"file://localhost" + esc(spaced),
		"FILE://" + esc(spaced),
		"file://" + esc(pct),
		"file://" + esc(bare),
		"file://" + pct, // not valid escaping: falls back to the literal path
	} {
		p, err := Params(link)
		if err != nil || string(p.Torrent) != "d4:infod4:name1:xee" || p.URIs != nil {
			t.Errorf("Params(%q) = %+v, %v; want the file's bytes", link, p, err)
		}
	}
	if _, err := Params("file://otherhost/x.torrent"); err == nil || errors.Is(err, ErrNotLink) || !strings.Contains(err.Error(), "not a file on this machine") {
		t.Errorf("other host gave %v", err)
	}
	if _, err := Params("file:///opt/no/such.torrent"); err == nil || errors.Is(err, ErrNotLink) {
		t.Errorf("missing file gave %v", err)
	}
	if _, err := Params(bare); !errors.Is(err, ErrNotLink) {
		t.Errorf("suffix-free plain path gave %v", err)
	}
}

func TestFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "download")
	if err := os.WriteFile(p, []byte("d4:infod4:name1:xee"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := File(p); err != nil || string(got.Torrent) != "d4:infod4:name1:xee" || got.URIs != nil {
		t.Fatalf("File = %+v, %v", got, err)
	}
	if _, err := File("/opt/a b/none"); err == nil {
		t.Fatal("missing file read")
	}
}
