package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
)

const hash40 = "0123456789abcdef0123456789abcdef01234567"

// notifyLog is what the fake notify-send was called with, one call per line.
func notifyLog(t *testing.T, dir string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(dir, "notify-send.log"))
	return string(b)
}

func TestOpenLinkMagnetNotifies(t *testing.T) {
	f := startFake(t)
	dir := testutil.FakeXDG(t)
	link := "magnet:?xt=urn:btih:" + hash40 + "&dn=Ubuntu"
	code, _, errOut := run(t, OpenLink, "", link)
	if code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if len(f.adds) != 1 || !f.adds[0].Confirm || f.adds[0].StartPaused || len(f.adds[0].URIs) != 1 || f.adds[0].URIs[0] != link {
		t.Fatalf("adds %+v", f.adds)
	}
	log := notifyLog(t, dir)
	for _, w := range []string{"--app-name=lazyaria", "--icon=in.psbhatnagar.lazyaria", "Added to lazyaria", "file"} {
		if !strings.Contains(log, w) {
			t.Errorf("notify log %q lacks %q", log, w)
		}
	}
}

func TestOpenLinkAskedNotifies(t *testing.T) {
	f := startFake(t)
	f.addState = store.Paused
	dir := testutil.FakeXDG(t)
	if code, _, errOut := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40); code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if log := notifyLog(t, dir); !strings.Contains(log, "Waiting in lazyaria file · open lazyaria to start") {
		t.Fatalf("notify log %q", log)
	}
}

func TestOpenLinkFileURL(t *testing.T) {
	f := startFake(t)
	dir := testutil.FakeXDG(t)
	p := filepath.Join(t.TempDir(), "My File.torrent")
	os.WriteFile(p, []byte("d4:infod4:name1:xee"), 0o600)
	if code, _, errOut := run(t, OpenLink, "", "file://"+strings.ReplaceAll(p, " ", "%20")); code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if len(f.adds) != 1 || string(f.adds[0].Torrent) != "d4:infod4:name1:xee" {
		t.Fatalf("adds %+v", f.adds)
	}
	if !strings.Contains(notifyLog(t, dir), "Added to lazyaria") {
		t.Fatal("no notification")
	}
}

func TestOpenLinkPathWithoutSuffix(t *testing.T) {
	f := startFake(t)
	testutil.FakeXDG(t)
	p := filepath.Join(t.TempDir(), "download")
	os.WriteFile(p, []byte("d4:infod4:name1:xee"), 0o600)
	if code, _, errOut := run(t, OpenLink, "", p); code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if len(f.adds) != 1 || string(f.adds[0].Torrent) != "d4:infod4:name1:xee" {
		t.Fatalf("adds %+v", f.adds)
	}
}

func TestOpenLinkSkipped(t *testing.T) {
	f := startFake(t)
	f.addErr = &daemon.SkippedError{Existing: &store.Job{ID: "x", Name: "Old", State: store.Done}}
	dir := testutil.FakeXDG(t)
	if code, _, errOut := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40); code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if log := notifyLog(t, dir); !strings.Contains(log, "Already in lazyaria Old") {
		t.Fatalf("notify log %q", log)
	}
}

func TestOpenLinkDuplicateIsAlreadyIn(t *testing.T) {
	f := startFake(t)
	f.addErr = &daemon.DuplicateError{Existing: &store.Job{ID: "x", Name: "Old", State: store.Done}}
	dir := testutil.FakeXDG(t)
	if code, _, errOut := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40); code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	if log := notifyLog(t, dir); !strings.Contains(log, "Already in lazyaria Old") {
		t.Fatalf("notify log %q", log)
	}
}

func TestOpenLinkEscapesMarkup(t *testing.T) {
	f := startFake(t)
	f.addErr = &daemon.SkippedError{Existing: &store.Job{ID: "x", Name: "<b>x</b>&y Schindler's \"List\"", State: store.Done}}
	dir := testutil.FakeXDG(t)
	if code, _, errOut := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40+"&dn=%3Cb%3Ex%3C/b%3E%26y"); code != 0 {
		t.Fatalf("code %d, %q", code, errOut)
	}
	log := notifyLog(t, dir)
	if !strings.Contains(log, "&lt;b&gt;x&lt;/b&gt;&amp;y Schindler's \"List\"") || strings.Contains(log, "<b>") || strings.Contains(log, "&#") {
		t.Fatalf("notify log %q", log)
	}
}

func TestOpenLinkErrorNotifies(t *testing.T) {
	f := startFake(t)
	f.addErr = &daemon.ExistsError{Path: "/x/a.iso"}
	dir := testutil.FakeXDG(t)
	code, _, _ := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40+"&dn=Ubuntu")
	if code != 4 {
		t.Fatalf("code %d, want 4", code)
	}
	log := notifyLog(t, dir)
	if !strings.Contains(log, "lazyaria could not add this link") || !strings.Contains(log, f.addErr.Error()) {
		t.Fatalf("notify log %q", log)
	}
}

func TestOpenLinkUnreachable(t *testing.T) {
	isolate(t)
	dir := testutil.FakeXDG(t)
	code, _, _ := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40)
	if code != 3 {
		t.Fatalf("code %d, want 3", code)
	}
	if !strings.Contains(notifyLog(t, dir), "lazyaria could not add this link") {
		t.Fatal("no error notification")
	}
}

func TestOpenLinkNoNotifySend(t *testing.T) {
	startFake(t)
	t.Setenv("PATH", t.TempDir()) // nothing on it, notify-send included
	code, _, errOut := run(t, OpenLink, "", "magnet:?xt=urn:btih:"+hash40)
	if code != 0 || strings.Contains(errOut, "notify-send") {
		t.Fatalf("code %d, %q", code, errOut)
	}
}

func TestOpenLinkMasksSecrets(t *testing.T) {
	for _, link := range []string{
		"magnet:?xt=urn:btih:" + hash40 + "&tr=https://user:pw@t.example/announce",
		"https://user:pw@example.com/a.iso?token=sekrit",
	} {
		f := startFake(t)
		f.addErr = fmt.Errorf("cannot fetch %s", link) // an error that quotes the link
		dir := testutil.FakeXDG(t)
		_, _, errOut := run(t, OpenLink, "", link)
		log := notifyLog(t, dir)
		if !strings.Contains(log, "lazyaria could not add this link") {
			t.Fatalf("no notification: %q", log)
		}
		for _, s := range []string{"pw", "user:", "sekrit"} {
			if strings.Contains(log, s) || strings.Contains(errOut, s) {
				t.Errorf("%q leaked %q: log %q, stderr %q", link, s, log, errOut)
			}
		}
	}
}

func TestOpenLinkArgs(t *testing.T) {
	testutil.FakeXDG(t)
	for _, args := range [][]string{nil, {"a", "b"}} {
		if code, _, _ := run(t, OpenLink, "", args...); code != 2 {
			t.Fatalf("%v: code %d, want 2", args, code)
		}
	}
}
