package demo

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	featuresPath = "../../site/src/data/features.json"
	framesDir    = "../../site/src/frames"
)

func siteFeatures(t *testing.T) []Feature {
	t.Helper()
	f, err := os.Open(featuresPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fs, err := LoadFeatures(f)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestRecordDeterministic(t *testing.T) {
	fs := siteFeatures(t)
	a, err := Record(fs, FrameCols, FrameRows)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Record(fs, FrameCols, FrameRows)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(a, b) {
		t.Fatal("two recordings differ")
	}
	if _, ok := a["hero.webp@1"]; !ok {
		t.Fatal("no hero.webp@1 frame")
	}
}

func TestRecordHasRealLabels(t *testing.T) {
	fs := []Feature{
		{File: "refresh.html", Beat: "expired", Status: "released", Size: 150 << 20, Order: 1},
		{File: "shell.html", Beat: "shell", Status: "released", Size: 10 << 20, Order: 2},
		{File: "later.html", Beat: "plain", Status: "waiting", Milestone: "v0.2", Size: 10 << 20, Order: 3},
	}
	got, err := Record(fs, FrameCols, FrameRows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 9 {
		t.Fatalf("%d frames, want 9 (refresh: before and 4 stretches, shell: 1 stretch, the hero, the roadmap and the install section)", len(got))
	}
	text := func(k string) string { return htmlText(got[k]) }
	if exp := text("refresh.html@s1"); !strings.Contains(exp, "refresh.html") || !strings.Contains(strings.ToLower(exp), "expired") {
		t.Errorf("expired frame lacks the file name or the expired-link text:\n%s", exp)
	}
	if rm := text("roadmap@1"); !strings.Contains(rm, "later.html") || !strings.Contains(rm, "v0.2") || !strings.Contains(rm, "Waiting") {
		t.Errorf("roadmap frame lacks the waiting feature, its milestone or the Waiting tab:\n%s", rm)
	}
	if text("install.sh@1") != text("shell.html@s0") {
		t.Error("the install frame is not the last release's finished frame")
	}
	done := text("shell.html@s0")
	if !strings.Contains(done, "shell.html") || !strings.Contains(done, "· ✓ done") {
		t.Errorf("done frame lacks the file name or the done label:\n%s", done)
	}
}

// htmlText is the frame's text with the tags dropped and entities undone.
func htmlText(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&", "&#34;", `"`, "&#39;", "'").Replace(b.String())
}

func TestANSIToHTMLEscapes(t *testing.T) {
	em := newScreen(20, 2)
	em.write("a<b&c>.iso \x1b[31mred\x1b[0m")
	got := em.html()
	for _, bad := range []string{"a<b", "&c", "c>."} {
		if strings.Contains(got, bad) {
			t.Errorf("%q not escaped in %s", bad, got)
		}
	}
	for _, want := range []string{"a&lt;b&amp;c&gt;.iso", `<span class="fg-1">red</span>`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if !strings.HasPrefix(got, `<pre class="tui">`) || !strings.HasSuffix(got, "</pre>") {
		t.Errorf("not one pre: %s", got)
	}
}

func TestFramesUpToDate(t *testing.T) {
	want, err := FrameFiles(siteFeatures(t))
	if err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(framesDir)
	if err != nil {
		t.Fatalf("%v; generate the frames with: go generate .", err)
	}
	have := map[string]bool{}
	for _, e := range ents {
		have[e.Name()] = true
	}
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(framesDir, name))
		if err != nil || string(got) != string(data) {
			t.Errorf("site/src/frames/%s is out of date; regenerate it with: go generate .", name)
		}
		delete(have, name)
	}
	for name := range have {
		t.Errorf("site/src/frames/%s is not a frame any more; regenerate with: go generate .", name)
	}
}

func TestFramesDrawFullBlocksAsBackground(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(framesDir, "refresh.html@s1.html"))
	if err != nil {
		t.Fatal(err)
	}
	h := string(b)
	if strings.Contains(h, "█") {
		t.Fatal("frame still holds U+2588 glyphs")
	}
	if !strings.Contains(h, `class="blk `) {
		t.Fatal("frame has no blk span for its piece run")
	}
}

func TestBeatsJSONUpToDate(t *testing.T) {
	want, err := BeatsJSON()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../site/src/data/beats.json")
	if err != nil || string(got) != string(want) {
		t.Error("site/src/data/beats.json is out of date; regenerate it with: go generate .")
	}
}

// Every stretch of every beat has a frame, and the stretch's label shows in it.
func TestRecordFramePerStretch(t *testing.T) {
	fs := siteFeatures(t)
	got, err := Record(fs, FrameCols, FrameRows)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Status != statusReleased {
			continue
		}
		for i, sg := range segsOf(f.Beat) {
			h, ok := got[segKey(f.File, i)]
			if !ok {
				t.Fatalf("no frame for %s stretch %d", f.File, i)
			}
			if sg.Label != "" && !strings.Contains(htmlText(h), sg.Label) {
				t.Errorf("%s stretch %d lacks %q", f.File, i, sg.Label)
			}
			if sg.F1 == 1 && sg.F0 == 1 && !strings.Contains(htmlText(h), "✓ done") {
				t.Errorf("%s stretch %d is done but its frame is not", f.File, i)
			}
		}
	}
}
