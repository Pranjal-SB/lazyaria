package browser

import (
	"os"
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
