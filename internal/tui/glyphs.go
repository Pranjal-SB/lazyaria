package tui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// fcListTimeout bounds the font lookup, which the command line starts in
// the background so the interface rarely waits for it.
const fcListTimeout = 500 * time.Millisecond

// sshVars are set in a session over SSH, where the fonts installed here
// say nothing about the terminal on the other end.
var sshVars = []string{"SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY"}

// fontFamilies is fcList, asked once per process.
var fontFamilies = sync.OnceValue(fcList)

// fcList is what `fc-list : family` prints; "" when fc-list is missing,
// fails or is too slow.
func fcList() string {
	ctx, cancel := context.WithTimeout(context.Background(), fcListTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, "fc-list", ":", "family")
	c.WaitDelay = fcListTimeout // a child left holding the output cannot keep the wait going
	out, err := c.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// NerdFontInstalled says whether ui.glyphs auto picks nerd: the session
// is not over SSH and fontconfig lists a Nerd Font. It cannot tell which
// font the terminal uses.
func NerdFontInstalled() bool { return nerdFontLocal(os.Getenv, fontFamilies) }

func nerdFontLocal(getenv func(string) string, families func() string) bool {
	for _, k := range sshVars {
		if getenv(k) != "" {
			return false
		}
	}
	return hasNerdFont(families())
}

// hasNerdFont reports whether fc-list's family list names a Nerd Font:
// "… Nerd Font", "… Nerd Font Mono", or the short "… NF", "NFM", "NFP".
func hasNerdFont(families string) bool {
	for _, f := range strings.FieldsFunc(families, func(r rune) bool { return r == ',' || r == '\n' }) {
		f = strings.ToLower(f)
		if strings.Contains(strings.ReplaceAll(f, " ", ""), "nerdfont") {
			return true
		}
		for _, w := range strings.Fields(f) {
			if w == "nf" || w == "nfm" || w == "nfp" {
				return true
			}
		}
	}
	return false
}

// glyphSet is the set ui.glyphs names, with auto made nerd when nerd
// says a Nerd Font is there, else unicode. A nil nerd finds none.
func glyphSet(setting string, nerd func() bool) string {
	if setting != "auto" {
		return setting
	}
	if nerd != nil && nerd() {
		return "nerd"
	}
	return "unicode"
}
