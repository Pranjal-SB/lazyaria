package daemon

import (
	"strings"
	"testing"
)

func FuzzCaptureParams(f *testing.F) {
	f.Add("https://h/a", "https://r/", "ua", "sid=1", "a.iso", int64(5), "chromium")
	f.Add("magnet:?xt=urn:btih:x", "", "", "c\r\nd", "../x", int64(-1), "firefox")
	f.Add("file:///etc/passwd", "", "", "", "", int64(0), "")
	f.Fuzz(func(t *testing.T, u, ref, ua, cookie, hint string, size int64, browser string) {
		p := CaptureParams{URL: u, Referer: ref, UserAgent: ua, Cookie: cookie, NameHint: hint, Size: size, Browser: browser}
		if checkCapture(&p) != nil {
			return
		}
		for _, v := range []string{p.URL, p.Referer, p.UserAgent, p.Cookie, p.NameHint, p.Browser, captureName(p)} {
			if strings.ContainsAny(v, "\r\n\x00\x7f") || strings.IndexFunc(v, func(r rune) bool { return r < 0x20 }) >= 0 {
				t.Fatalf("accepted a control character in %q", v)
			}
		}
		if p.Size < 0 || p.Size > maxCaptureSize {
			t.Fatalf("size %d", p.Size)
		}
	})
}
