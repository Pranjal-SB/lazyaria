package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/ytdlp"
)

// videoRig makes the rig resolve with a fake yt-dlp that prints fixture, and
// counts how often it ran.
func videoRig(t *testing.T, fixture string, found bool, page bool) (*rig, *int) {
	t.Helper()
	r := newRig(t)
	fx, _ := filepath.Abs(filepath.Join("testdata", "ytdlp", fixture))
	runs := 0
	r.m.video = videoHooks{
		detect: func(context.Context, config.Settings) ytdlp.Report {
			if !found {
				return ytdlp.Report{}
			}
			return ytdlp.Report{Path: "/fake/yt-dlp", Version: "2026.12.12"}
		},
		sniff: func(context.Context, string) bool { return page },
		newResolver: func(bin, rt string) resolver {
			res := newResolver(bin, rt)
			res.run = func(context.Context, ...string) ([]byte, []byte, error) {
				runs++
				b, err := os.ReadFile(fx)
				if strings.HasSuffix(fixture, ".txt") {
					return nil, b, errors.New("exit status 1")
				}
				return b, nil, err
			}
			return res
		},
	}
	return r, &runs
}

func TestResolveAddKeepsEntryAwayFromEngine(t *testing.T) {
	r, _ := videoRig(t, "single.json", true, true)
	j := r.add(t, AddParams{URIs: []string{"https://example.com/watch/1"}})
	if j.URIs[0] != "https://media.example.com/clip.mp4?token=abc" {
		t.Fatalf("job link = %v", j.URIs)
	}
	var e resolverEntry
	if err := json.Unmarshal([]byte(r.get(t, j.ID).Options[ResolverOption]), &e); err != nil {
		t.Fatalf("stored entry: %v", err)
	}
	if e.Page != "https://example.com/watch/1" || e.Kind != "yt-dlp" || e.Version != "2026.12.12" || e.Selector != "-S res:1080" || e.Count != 0 {
		t.Errorf("entry = %+v", e)
	}
	if len(r.e.adds) != 1 {
		t.Fatalf("engine adds = %d", len(r.e.adds))
	}
	got := r.e.adds[0]
	if _, ok := got.Options[ResolverOption]; ok {
		t.Error("the resolver entry reached the engine")
	}
	if _, ok := got.Options["cookies"]; ok {
		t.Error("cookies reached the engine")
	}
	if got.URIs[0] != j.URIs[0] {
		t.Errorf("engine link = %v", got.URIs)
	}
	h := got.Options["header"]
	for _, want := range []string{"User-Agent: Mozilla/5.0", "Referer: https://example.com/watch", "Cookie: session=abc123"} {
		if !strings.Contains(h, want) {
			t.Errorf("header option %q lacks %q", h, want)
		}
	}
	for _, k := range []string{"user-agent", "referer"} {
		if _, ok := got.Options[k]; ok {
			t.Errorf("%s went to plain options", k)
		}
	}
	if !slices.Contains(SecretOptions, "cookies") {
		t.Error("cookies is not a secret option")
	}
}

func TestResolveAddSecretsLeaveWithDoneJob(t *testing.T) {
	r, _ := videoRig(t, "single.json", true, true)
	j := r.add(t, AddParams{URIs: []string{"https://example.com/watch/1"}})
	if r.get(t, j.ID).Options["header"] == "" {
		t.Fatal("header not stored")
	}
	x := r.get(t, j.ID)
	dropSecrets(x)
	if _, ok := x.Options["header"]; ok {
		t.Error("header survived dropSecrets")
	}
}

func TestResolveAddPlainLinkUntouched(t *testing.T) {
	r, runs := videoRig(t, "single.json", true, true)
	j := r.add(t, AddParams{URIs: []string{"https://example.com/a.iso"}})
	if *runs != 0 || j.URIs[0] != "https://example.com/a.iso" {
		t.Fatalf("file link resolved: runs=%d uris=%v", *runs, j.URIs)
	}
	if _, ok := r.get(t, j.ID).Options[ResolverOption]; ok {
		t.Error("plain link got a resolver entry")
	}
	r, runs = videoRig(t, "single.json", true, false)
	j = r.add(t, AddParams{URIs: []string{"https://example.com/download"}})
	if *runs != 0 || j.URIs[0] != "https://example.com/download" {
		t.Fatalf("non-HTML link resolved: runs=%d uris=%v", *runs, j.URIs)
	}
	r, runs = videoRig(t, "single.json", false, true)
	j = r.add(t, AddParams{URIs: []string{"https://example.com/page"}})
	if *runs != 0 || j.URIs[0] != "https://example.com/page" {
		t.Fatalf("resolved without yt-dlp: runs=%d uris=%v", *runs, j.URIs)
	}
}

func TestResolveAddDetectsToolsOnlyForPages(t *testing.T) {
	detects := 0
	for _, tc := range []struct {
		page        bool
		wantDetects int
		wantRuns    int
	}{{false, 0, 0}, {true, 1, 1}} {
		r, runs := videoRig(t, "single.json", true, tc.page)
		detect := r.m.video.detect
		r.m.video.detect = func(ctx context.Context, s config.Settings) ytdlp.Report {
			detects++
			return detect(ctx, s)
		}
		detects = 0
		r.add(t, AddParams{URIs: []string{"https://example.com/download?id=3"}})
		if detects != tc.wantDetects || *runs != tc.wantRuns {
			t.Errorf("page=%v: detects=%d runs=%d, want %d and %d", tc.page, detects, *runs, tc.wantDetects, tc.wantRuns)
		}
	}
}

func TestResolveAddUnsupportedFallsBack(t *testing.T) {
	r, runs := videoRig(t, "unsupported.txt", true, true)
	j := r.add(t, AddParams{URIs: []string{"https://example.com/page"}})
	if *runs != 1 || j.URIs[0] != "https://example.com/page" {
		t.Fatalf("fallback: runs=%d uris=%v", *runs, j.URIs)
	}
	if _, ok := r.get(t, j.ID).Options[ResolverOption]; ok {
		t.Error("fallback job got a resolver entry")
	}
	// --video never falls back.
	r, _ = videoRig(t, "unsupported.txt", true, true)
	if _, err := r.m.Add(bg, AddParams{URIs: []string{"https://example.com/page"}, Dir: r.dir, Video: true}); err == nil {
		t.Fatal("--video on an unsupported page was added")
	}
}

func TestResolveAddVideoSkipsSniffAndNeedsYtdlp(t *testing.T) {
	r, runs := videoRig(t, "single.json", true, false)
	j := r.add(t, AddParams{URIs: []string{"https://example.com/clip.mp4"}, Video: true})
	if *runs != 1 || j.URIs[0] != "https://media.example.com/clip.mp4?token=abc" {
		t.Fatalf("--video: runs=%d uris=%v", *runs, j.URIs)
	}
	r, _ = videoRig(t, "single.json", false, true)
	_, err := r.m.Add(bg, AddParams{URIs: []string{"https://example.com/page"}, Dir: r.dir, Video: true})
	if _, ok := errors.AsType[*BadRequestError](err); !ok || !strings.Contains(err.Error(), "lazyaria doctor") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveAddNeedsVideoModule(t *testing.T) {
	for _, f := range []string{"pair.json", "hls.json", "playlist.json"} {
		r, _ := videoRig(t, f, true, true)
		_, err := r.m.Add(bg, AddParams{URIs: []string{"https://example.com/page"}, Dir: r.dir})
		if _, ok := errors.AsType[*BadRequestError](err); !ok || !errors.Is(err, ErrNeedsVideoModule) {
			t.Errorf("%s: err = %v", f, err)
		}
		if len(r.e.adds) != 0 {
			t.Errorf("%s: a job reached the engine", f)
		}
	}
}

func TestResolveAddExtractorErrorShown(t *testing.T) {
	r, _ := videoRig(t, "extractor_error.txt", true, true)
	_, err := r.m.Add(bg, AddParams{URIs: []string{"https://example.com/page"}, Dir: r.dir})
	if _, ok := errors.AsType[*BadRequestError](err); !ok || !strings.Contains(err.Error(), "ERROR:") {
		t.Fatalf("err = %v", err)
	}
}

func TestEngineOptionsStripsPrivateKeys(t *testing.T) {
	in := map[string]string{"split": "4", ResolverOption: "{}", "cookies": "x"}
	out := engineOptions(in)
	if len(out) != 1 || out["split"] != "4" || len(in) != 3 {
		t.Errorf("out = %v, in = %v", out, in)
	}
}
