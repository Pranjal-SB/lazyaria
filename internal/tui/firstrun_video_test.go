package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fakeYtdlp writes a yt-dlp that prints a version and returns its path.
func fakeYtdlp(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho 2026.12.12\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func videoFirstRun(t *testing.T, path string) Model {
	o := firstRunOptions(t, newFakeDaemon())
	o.Settings.Video.YtdlpPath = path
	m := update(New(o), tea.WindowSizeMsg{Width: 120, Height: 32}, connectedMsg{d: newFakeDaemon()})
	m.firstShown = false // connecting already asked once, with the command dropped
	m, cmd := m.maybeFirstRun()
	return update(m, cmd().(firstRunListMsg))
}

// Without yt-dlp the screen says how to get it and offers no runtime.
func TestFirstRunVideoMissing(t *testing.T) {
	m := videoFirstRun(t, "/nonexistent/yt-dlp")
	if m.first.offered(frRuntime) || m.videoNote() != textVideoMissing {
		t.Fatalf("offered %v, note %q", m.first.offered(frRuntime), m.videoNote())
	}
}

// With yt-dlp the runtime choice shows, and a changed one is saved.
func TestFirstRunVideoRuntimeSaved(t *testing.T) {
	m := videoFirstRun(t, fakeYtdlp(t))
	if !m.first.offered(frRuntime) || !m.first.video.Found() {
		t.Fatalf("not offered: %+v", m.first.video)
	}
	m.first.setFocus(frRuntime)
	m.first.change(1)
	if got := m.first.values().runtime; got != "deno" {
		t.Fatalf("runtime %q, want deno", got)
	}
	m.first.choice[2] = -1 // none, as set in the file: kept
	if got := m.first.values().runtime; got != m.first.was.runtime {
		t.Fatalf("runtime %q, want %q", got, m.first.was.runtime)
	}
}

// The detection result comes in the list message, read by the command.
func TestFirstRunVideoDetected(t *testing.T) {
	m := videoFirstRun(t, fakeYtdlp(t))
	if m.first.video.Version != "2026.12.12" {
		t.Fatalf("detected %+v", m.first.video)
	}
}
