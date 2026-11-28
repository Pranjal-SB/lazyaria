package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

func TestPlainDropsControls(t *testing.T) {
	in := "a\x1b[2Jb\x1b]0;title\x07c\u009b2Jd\x9be\r\n\tf"
	got := plain(in)
	for _, bad := range []string{"\x1b", "\x07", "\u009b", "\r"} {
		if strings.Contains(got, bad) {
			t.Errorf("plain(%q) = %q keeps %q", in, got, bad)
		}
	}
	if !strings.Contains(got, "\n") || !strings.Contains(got, " f") {
		t.Errorf("plain(%q) = %q lost a newline or a tab", in, got)
	}
}

// An error text comes off the network too; it must not reach the terminal raw.
func TestNotesErrorIsPlain(t *testing.T) {
	m := updateModel(t, ipc.Update{Latest: "0.2.0", Available: true, NotesURL: "https://example.com/n"}, "unicode")
	m.o.Notes = func(context.Context, string) (string, error) {
		return "", errors.New("bad gateway \x1b]0;pwned\x07\u009b2J")
	}
	m, cmd := m.update(key("n"))
	m, _ = m.update(cmd())
	body := m.overlay(m.layout()).body
	if strings.Contains(body, "\x07") || strings.Contains(body, "\u009b") || strings.Contains(body, "]0;pwned\x07") {
		t.Fatalf("control characters from the error reached the screen: %q", body)
	}
	if !strings.Contains(body, "bad gateway") {
		t.Fatalf("no error on screen: %q", body)
	}
}
