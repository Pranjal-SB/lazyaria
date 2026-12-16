package ytdlp

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/config"
)

func fake(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func ytdlpScript(version string, ejs bool) string {
	banner := "[debug] Optional libraries: certifi-2026.1.1"
	if ejs {
		banner += ", yt_dlp_ejs-0.9.0"
	}
	return `if [ "$1" = "--version" ]; then echo ` + version + `; exit 0; fi
echo '` + banner + `'; exit 2`
}

func settings(t *testing.T, dir string) config.Settings {
	t.Helper()
	t.Setenv("PATH", dir)
	s, _, _, err := config.Load("", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return *s
}

func TestDetectMissing(t *testing.T) {
	r := Detect(context.Background(), settings(t, t.TempDir()))
	if r.Found() || RuntimeArg(r) != "" {
		t.Fatalf("report = %+v", r)
	}
}

func TestDetectRuntimeWithoutYtdlp(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "node", "echo v22.1.0")
	r := Detect(context.Background(), settings(t, dir))
	if r.Found() || !r.Runtime.OK || r.Runtime.Name != "node" {
		t.Fatalf("report = %+v", r)
	}
}

func TestDetectYtdlp(t *testing.T) {
	dir := t.TempDir()
	bin := fake(t, dir, "yt-dlp", ytdlpScript("2026.12.12", true))
	now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	r := Detect(context.Background(), settings(t, dir))
	if r.Path != bin || r.Version != "2026.12.12" || r.AgeDays != 8 || r.Stale() || !r.EJS {
		t.Fatalf("report = %+v", r)
	}
}

func TestDetectOldYtdlpNoEJS(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "yt-dlp", ytdlpScript("2026.01.05", false))
	now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	r := Detect(context.Background(), settings(t, dir))
	if !r.Stale() || r.EJS || r.AgeDays < 300 {
		t.Fatalf("report = %+v", r)
	}
}

func TestDetectYtdlpPathSetting(t *testing.T) {
	dir := t.TempDir()
	bin := fake(t, dir, "mine", ytdlpScript("2026.12.12", false))
	s := settings(t, t.TempDir())
	s.Video.YtdlpPath = bin
	if r := Detect(context.Background(), s); r.Path != bin {
		t.Fatalf("path = %q", r.Path)
	}
}

func TestRuntimeOrder(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "yt-dlp", ytdlpScript("2026.12.12", false))
	qjs := fake(t, dir, "qjs", "echo 'QuickJS version 2025-09-13'")
	r := Detect(context.Background(), settings(t, dir))
	if r.Runtime.Name != "quickjs" || !r.Runtime.OK || r.Runtime.Path != qjs || RuntimeArg(r) != "quickjs:"+qjs {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
	node := fake(t, dir, "node", "echo v22.1.0")
	r = Detect(context.Background(), settings(t, dir))
	if r.Runtime.Name != "node" || RuntimeArg(r) != "node:"+node {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
	deno := fake(t, dir, "deno", "echo 'deno 2.3.1 (stable, release, x86_64-unknown-linux-gnu)'; echo 'v8 13.0'")
	r = Detect(context.Background(), settings(t, dir))
	if r.Runtime.Name != "deno" || r.Runtime.Version != "2.3.1" || RuntimeArg(r) != "deno:"+deno {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
}

func TestRuntimeTooOld(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "yt-dlp", ytdlpScript("2026.12.12", false))
	fake(t, dir, "deno", "echo 'deno 2.2.9'")
	fake(t, dir, "node", "echo v20.11.0")
	fake(t, dir, "qjs", "echo 'QuickJS version 2025-04-25'")
	s := settings(t, dir)
	r := Detect(context.Background(), s)
	if r.Runtime.OK || RuntimeArg(r) != "" {
		t.Fatalf("auto accepted an old runtime: %+v", r.Runtime)
	}
	s.Video.JSRuntime = "node"
	r = Detect(context.Background(), s)
	if r.Runtime.Name != "node" || r.Runtime.OK || r.Runtime.Version != "20.11.0" {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
}

func TestRuntimeAutoSkipsOldForNewer(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "yt-dlp", ytdlpScript("2026.12.12", false))
	fake(t, dir, "deno", "echo 'deno 1.46.0'")
	fake(t, dir, "node", "echo v22.0.0")
	r := Detect(context.Background(), settings(t, dir))
	if r.Runtime.Name != "node" || !r.Runtime.OK {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
}

func TestRuntimeChoiceAndNone(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "yt-dlp", ytdlpScript("2026.12.12", false))
	fake(t, dir, "deno", "echo 'deno 2.5.0'")
	node := fake(t, dir, "node", "echo v24.0.0")
	s := settings(t, dir)
	s.Video.JSRuntime = "node"
	if r := Detect(context.Background(), s); RuntimeArg(r) != "node:"+node {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
	s.Video.JSRuntime = "quickjs"
	if r := Detect(context.Background(), s); r.Runtime.Name != "" {
		t.Fatalf("missing chosen runtime should be empty: %+v", r.Runtime)
	}
	s.Video.JSRuntime = "none"
	if r := Detect(context.Background(), s); r.Runtime.Name != "" || RuntimeArg(r) != "" {
		t.Fatalf("runtime = %+v", r.Runtime)
	}
}

func TestSelector(t *testing.T) {
	for in, want := range map[string]string{
		"best": "-S res", "1080p": "-S res:1080", "720p": "-S res:720", "audio": "-f ba",
		"-S res:480": "-S res:480", "-f bv*+ba": "-f bv*+ba",
	} {
		got, err := Selector(in)
		if err != nil || got != want {
			t.Errorf("Selector(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "4k", "-S ", "-x foo", "res:1080"} {
		if got, err := Selector(in); err == nil {
			t.Errorf("Selector(%q) = %q, want an error", in, got)
		}
	}
}
