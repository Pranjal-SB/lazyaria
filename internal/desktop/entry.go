package desktop

import (
	"errors"
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// execQuote quotes a path for the Exec key as the Desktop Entry spec says,
// then escapes it as a string value: backslashes and field codes are doubled.
func execQuote(exe string) (string, error) {
	if strings.Contains(exe, "\n") {
		return "", errors.New("the path of lazyaria contains a newline: " + strings.ReplaceAll(exe, "\n", `\n`))
	}
	if strings.ContainsAny(exe, " \t\"'\\><~|&;$*?#()`") {
		exe = `"` + strings.NewReplacer(`"`, `\"`, "`", "\\`", "$", `\$`, `\`, `\\`).Replace(exe) + `"`
	}
	return strings.NewReplacer(`\`, `\\`, "%", "%%").Replace(exe), nil
}

// entryExe undoes execQuote for the first argument of the Exec line; "" when
// there is none.
func entryExe(content string) string {
	var v string
	for _, l := range strings.Split(content, "\n") {
		if s, ok := strings.CutPrefix(l, "Exec="); ok {
			v = s
			break
		}
	}
	if v == "" {
		return ""
	}
	v = strings.ReplaceAll(v, `\\`, `\`)
	var out strings.Builder
	quoted := strings.HasPrefix(v, `"`)
	if quoted {
		v = v[1:]
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case quoted && c == '"', !quoted && c == ' ':
			return out.String()
		case quoted && c == '\\' && i+1 < len(v):
			i++
			out.WriteByte(v[i])
		case c == '%' && i+1 < len(v) && v[i+1] == '%':
			i++
			out.WriteByte('%')
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

func appEntry(exe string) (string, error) {
	q, err := execQuote(exe)
	if err != nil {
		return "", err
	}
	return "[Desktop Entry]\nType=Application\nName=lazyaria\nGenericName=Download manager\n" +
		"Comment=Download files, torrents and magnet links\nExec=" + q + "\nTerminal=true\n" +
		"Icon=" + browser.IconName + "\nCategories=Network;FileTransfer;\nKeywords=download;aria2;torrent;\n", nil
}

func linksEntry(exe string) (string, error) {
	q, err := execQuote(exe)
	if err != nil {
		return "", err
	}
	return "[Desktop Entry]\nType=Application\nName=lazyaria\n" +
		"Comment=Adds magnet links and .torrent files to lazyaria\nExec=" + q + " open-link %u\nTerminal=false\n" +
		"NoDisplay=true\nIcon=" + browser.IconName + "\nMimeType=x-scheme-handler/magnet;application/x-bittorrent;\n", nil
}
