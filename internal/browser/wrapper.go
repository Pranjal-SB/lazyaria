package browser

import (
	"os"
	"path/filepath"
	"strings"
)

const wrapperHead = "#!/bin/sh\nexec "
const wrapperTail = " nm-host \"$@\"\n"

// wrapperScript is what the browser starts. A wrapper is needed because
// main treats an argument holding "://" as a link to add, and the browser
// passes the extension's origin.
func wrapperScript(exe string) string {
	return wrapperHead + "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'" + wrapperTail
}

// wrapperExe reads the binary a wrapper script runs; "" when the file is
// not one of ours.
func wrapperExe(path string) string {
	b, err := os.ReadFile(path)
	s := string(b)
	if err != nil || !strings.HasPrefix(s, wrapperHead+"'") || !strings.HasSuffix(s, "'"+wrapperTail) {
		return ""
	}
	q := s[len(wrapperHead)+1 : len(s)-len(wrapperTail)-1]
	return strings.ReplaceAll(q, `'\''`, "'")
}

// StableExe is the path the wrapper should run. os.Executable resolves
// symlinks, so under mise or linuxbrew it is a versioned path that goes away
// on cleanup. When the `lazyaria` on PATH is the same file, that unresolved
// PATH entry survives an upgrade and is used instead.
func StableExe(e Env, exe string) string {
	if e.LookPath == nil {
		return exe
	}
	p, err := e.LookPath("lazyaria")
	if err != nil {
		return exe
	}
	if p, err = filepath.Abs(p); err != nil {
		return exe
	}
	a, err1 := filepath.EvalSymlinks(p)
	b, err2 := filepath.EvalSymlinks(exe)
	if err1 != nil || err2 != nil || a != b {
		return exe
	}
	return p
}
