package daemon

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func resolveFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "ytdlp", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPickFromJSONSingleFile(t *testing.T) {
	p, err := pickFromJSON(resolveFixture(t, "single.json"), "-S res:1080")
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	if p.URL != "https://media.example.com/clip.mp4?token=abc" {
		t.Errorf("url = %q", p.URL)
	}
	if p.Title != "A clip" || p.Ext != "mp4" {
		t.Errorf("title/ext = %q/%q", p.Title, p.Ext)
	}
	want := map[string]string{"User-Agent": "Mozilla/5.0 (X11; Linux x86_64)", "Referer": "https://example.com/watch", "Cookie": "session=abc123"}
	if len(p.Headers) != len(want) {
		t.Errorf("headers = %v, want only %v", p.Headers, want)
	}
	for k, v := range want {
		if p.Headers[k] != v {
			t.Errorf("header %s = %q, want %q", k, p.Headers[k], v)
		}
	}
}

func TestPickFromJSONNeedsVideoModule(t *testing.T) {
	for _, name := range []string{"pair.json", "hls.json", "playlist.json"} {
		_, err := pickFromJSON(resolveFixture(t, name), "")
		if !errors.Is(err, ErrNeedsVideoModule) || err.Error() != videoModuleMessage {
			t.Errorf("%s: want the video module error, got %v", name, err)
		}
	}
}

func TestPickFromJSONGarbage(t *testing.T) {
	_, err := pickFromJSON([]byte("not json"), "")
	if _, ok := errors.AsType[*resolverError](err); !ok {
		t.Fatalf("want a resolver error, got %v", err)
	}
	if strings.Contains(err.Error(), "not json") {
		t.Errorf("error echoes yt-dlp's output: %v", err)
	}
}

func fakeRun(t *testing.T, fixture string, got *[]string) func(context.Context, ...string) ([]byte, []byte, error) {
	return func(_ context.Context, args ...string) ([]byte, []byte, error) {
		*got = args
		return resolveFixture(t, fixture), nil, nil
	}
}

func TestResolvePickArgs(t *testing.T) {
	var got []string
	r := resolver{bin: "yt-dlp", runtimeArg: "deno:/usr/bin/deno", now: time.Now, run: fakeRun(t, "single.json", &got)}
	if _, err := r.pick(context.Background(), "https://example.com/page", "-S res:720", "/run/laria-cookie-1/cookies.txt"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-J", "--ignore-config", "--no-playlist", "--js-runtimes", "deno:/usr/bin/deno", "--cookies", "/run/laria-cookie-1/cookies.txt", "-S", "res:720"} {
		if !slices.Contains(got, want) {
			t.Errorf("args %q lack %q", got, want)
		}
	}
	if got[len(got)-1] != "https://example.com/page" || got[len(got)-2] != "--" {
		t.Errorf("page is not the last arg after --: %q", got)
	}
}

func TestResolvePickOmitsEmptyOptions(t *testing.T) {
	var got []string
	r := resolver{bin: "yt-dlp", now: time.Now, run: fakeRun(t, "single.json", &got)}
	if _, err := r.pick(context.Background(), "https://example.com/page", "-f ba", ""); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(got, "--cookies") || slices.Contains(got, "--js-runtimes") {
		t.Errorf("args %q set an option with no value", got)
	}
	if !slices.Contains(got, "-f") || !slices.Contains(got, "ba") {
		t.Errorf("args %q lack the -f selector", got)
	}
}

func TestResolvePickErrors(t *testing.T) {
	cookie := "/run/laria-cookie-9/cookies.txt"
	for _, c := range []struct {
		name   string
		stderr string
		err    error
		check  func(error) bool
	}{
		{"last ERROR line only", string(resolveFixture(t, "extractor_error.txt")), errors.New("exit status 1"), func(e error) bool {
			return e.Error() == "ERROR: [site:clip] abc: This clip is unavailable"
		}},
		{"unsupported", string(resolveFixture(t, "unsupported.txt")), errors.New("exit status 1"), func(e error) bool { return errors.Is(e, ErrUnsupportedURL) }},
		{"cookie path hidden", "ERROR: cannot read " + cookie + "\n", errors.New("exit status 1"), func(e error) bool {
			return !strings.Contains(e.Error(), cookie) && strings.Contains(e.Error(), "cannot read")
		}},
		{"no ERROR line", "WARNING: secret stuff\n", errors.New("exit status 1"), func(e error) bool { return !strings.Contains(e.Error(), "secret") }},
		{"missing binary", "", &exec.Error{Name: "yt-dlp", Err: exec.ErrNotFound}, func(e error) bool { return strings.Contains(e.Error(), "not installed") }},
	} {
		r := resolver{bin: "yt-dlp", now: time.Now, run: func(context.Context, ...string) ([]byte, []byte, error) {
			return nil, []byte(c.stderr), c.err
		}}
		_, err := r.pick(context.Background(), "https://example.com/page", "-S res:1080", cookie)
		if err == nil || !c.check(err) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

func fakeYtdlp(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResolveSubprocess(t *testing.T) {
	fixture, _ := filepath.Abs(filepath.Join("testdata", "ytdlp", "single.json"))
	r := newResolver(fakeYtdlp(t, "cat '"+fixture+"'\n"), "")
	p, err := r.pick(context.Background(), "https://example.com/page", "-S res:1080", "")
	if err != nil || p.URL == "" {
		t.Fatalf("pick = %+v, %v", p, err)
	}

	r = newResolver(fakeYtdlp(t, "echo 'ERROR: Unsupported URL: x' >&2\nexit 1\n"), "")
	if _, err := r.pick(context.Background(), "https://example.com/file", "", ""); !errors.Is(err, ErrUnsupportedURL) {
		t.Fatalf("want unsupported, got %v", err)
	}

	r = newResolver(filepath.Join(t.TempDir(), "absent"), "")
	if _, err := r.pick(context.Background(), "https://example.com/page", "", ""); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("want a missing-binary error, got %v", err)
	}
}

func TestResolveSubprocessTimeout(t *testing.T) {
	r := newResolver(fakeYtdlp(t, "exec sleep 30\n"), "")
	r.timeout = 200 * time.Millisecond
	start := time.Now()
	_, err := r.pick(context.Background(), "https://example.com/page", "", "")
	if err == nil || !strings.Contains(err.Error(), "took longer") {
		t.Fatalf("want a timeout error, got %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("timeout did not stop the process promptly")
	}
}

func TestCookieFile(t *testing.T) {
	dir := t.TempDir()
	path, cleanup, err := writeCookieFile(dir, []cookieRecord{
		{Name: "sid", Value: "v1", Domain: ".example.com", Path: "/", Secure: true, HTTPOnly: true, Expires: 1900000000},
		{Name: "pref", Value: "dark", Domain: "example.com"},
		{Name: "bad", Value: "a\nb", Domain: "example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, %v", fi, err)
	}
	di, _ := os.Stat(filepath.Dir(path))
	if di.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %v", di.Mode().Perm())
	}
	got, _ := os.ReadFile(path)
	want := "# Netscape HTTP Cookie File\n" +
		"#HttpOnly_.example.com\tTRUE\t/\tTRUE\t1900000000\tsid\tv1\n" +
		"example.com\tFALSE\t/\tFALSE\t0\tpref\tdark\n"
	if string(got) != want {
		t.Errorf("file =\n%q\nwant\n%q", got, want)
	}
	cleanup()
	cleanup()
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("cookie folder survived cleanup: %v", err)
	}
}

func TestSweepCookieFiles(t *testing.T) {
	dir := t.TempDir()
	p1, _, _ := writeCookieFile(dir, nil)
	p2, _, _ := writeCookieFile(dir, nil)
	keep := filepath.Join(dir, "other")
	if err := os.Mkdir(keep, 0o700); err != nil {
		t.Fatal(err)
	}
	sweepCookieFiles(dir)
	for _, p := range []string{p1, p2} {
		if _, err := os.Stat(filepath.Dir(p)); !os.IsNotExist(err) {
			t.Errorf("%s survived the sweep", p)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("sweep removed an unrelated folder: %v", err)
	}
}
