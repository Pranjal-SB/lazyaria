// Command lazyaria-frames records the terminal interface running against
// the simulated daemon and writes the screens as HTML for the website, to
// show before the live terminal loads, on phones, with reduced motion and
// without JavaScript. Run it with go generate at the repository root.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Pranjal-SB/lazyaria/internal/demo"
)

func main() {
	features := flag.String("features", "site/src/data/features.json", "the feature list")
	out := flag.String("out", "site/src/frames", "where the frames go")
	beats := flag.String("beats", "site/src/data/beats.json", "where the beat table goes")
	flag.Parse()
	// It changes the width of box-drawing characters, so the frames would not
	// fit the grid the page draws them on.
	if os.Getenv("RUNEWIDTH_EASTASIAN") != "" {
		fmt.Fprintln(os.Stderr, "lazyaria-frames: unset RUNEWIDTH_EASTASIAN: it changes the width of box characters")
		os.Exit(1)
	}
	if err := run(*features, *out, *beats); err != nil {
		fmt.Fprintln(os.Stderr, "lazyaria-frames:", err)
		os.Exit(1)
	}
}

func run(features, out, beats string) error {
	f, err := os.Open(features)
	if err != nil {
		return err
	}
	defer f.Close()
	fs, err := demo.LoadFeatures(f)
	if err != nil {
		return err
	}
	files, err := demo.FrameFiles(fs)
	if err != nil {
		return err
	}
	// Frames of features that are gone must not stay behind.
	old, _ := filepath.Glob(filepath.Join(out, "*"))
	for _, p := range old {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil {
			return err
		}
	}
	b, err := demo.BeatsJSON()
	if err != nil {
		return err
	}
	return os.WriteFile(beats, b, 0o644)
}
