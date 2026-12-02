package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// xdgMime answers `query default TYPE` and edits $XDG_CONFIG_HOME/mimeapps.list
// for `default ID TYPE...`. Query reads the user file, then $FAKE_XDG_SYSTEM.
// $FAKE_XDG_FAIL=query|default makes that subcommand exit 1.
// It calls awk and mkdir by absolute path so it works with PATH set to the
// fake dir only.
const xdgMime = `#!/bin/sh
echo "$*" >> '%LOG%'
[ "$FAKE_XDG_FAIL" = "$1" ] && exit 1
user="$XDG_CONFIG_HOME/mimeapps.list"
case "$1" in
query)
	[ "$2" = default ] || exit 0
	files=""
	[ -f "$user" ] && files="$user"
	[ -n "$FAKE_XDG_SYSTEM" ] && [ -f "$FAKE_XDG_SYSTEM" ] && files="$files $FAKE_XDG_SYSTEM"
	[ -n "$files" ] || exit 0
	/usr/bin/awk -v t="$3" '
		/^\[/ { insec = ($0 == "[Default Applications]"); next }
		insec && !done && index($0, t "=") == 1 {
			v = substr($0, length(t) + 2); split(v, a, ";"); print a[1]; done = 1
		}' $files
	exit 0 ;;
default)
	id="$2"; shift 2
	/bin/mkdir -p "$XDG_CONFIG_HOME"
	[ -f "$user" ] || user_in=/dev/null
	/usr/bin/awk -v id="$id" -v types="$*" -v out="$user" '
		function flush(   i) {
			for (i = 1; i <= n; i++) if (T[i] in pend) { o[++m] = T[i] "=" id ";"; delete pend[T[i]] }
		}
		BEGIN { n = split(types, T, " "); for (i = 1; i <= n; i++) pend[T[i]] = 1 }
		/^\[/ { if (insec) flush(); insec = ($0 == "[Default Applications]"); if (insec) seen = 1; o[++m] = $0; next }
		insec { k = $0; sub(/=.*/, "", k); if (k in pend) { o[++m] = k "=" id ";"; delete pend[k]; next } }
		{ o[++m] = $0 }
		END {
			if (insec) flush()
			else if (!seen) { o[++m] = "[Default Applications]"; flush() }
			printf "" > out
			for (i = 1; i <= m; i++) print o[i] > out
		}' "${user_in:-$user}"
	exit 0 ;;
esac
exit 0
`

// FakeXDG puts fake xdg-mime, update-desktop-database and notify-send in a
// new temp dir and prepends it to PATH (t.Setenv). Each logs its argv, one
// call per line, to <dir>/<tool>.log. xdg-mime also answers `query default`
// and edits mimeapps.list (see xdgMime); the others use shell builtins only.
func FakeXDG(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for _, tool := range []string{"xdg-mime", "update-desktop-database", "notify-send"} {
		log := filepath.Join(dir, tool+".log")
		script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n"
		if tool == "xdg-mime" {
			script = strings.Replace(xdgMime, "%LOG%", log, 1)
		}
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}
