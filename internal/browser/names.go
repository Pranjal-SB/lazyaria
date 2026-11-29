// Package browser holds what lazyaria shares with its browser extension:
// the names both sides agree on, and the native messaging wire shapes.
package browser

import (
	"crypto/sha256"
	"encoding/base64"
)

// These names are not final. Each lives here once; extension/src/names.js is
// generated from them by go generate, and every manifest is built from them
// at run or build time.
const (
	HostName = "in.psbhatnagar.lazyaria"
	GeckoID  = "lazyaria@psbhatnagar.in"
	// ChromiumKey is the base64 DER public key of the extension's signing
	// key. It fixes the Chromium extension ID.
	ChromiumKey = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAud0shnOHSMLkAEJU9ivgN5Zq8i+BteMufZUiKZWnhmMM4qFyJILnLcZfgPJslzWet4j0t022L8CTxrQdA4BX9IdsCumRtmG256ds1eLf65GFVfrn3QtKizWEs11fxr8YxwvfQWNyhTdvHrtjg3NiRpodYxsOWSmb7UR4dceFkOE/aWVZZ4MKOjL9WuKqm65pzYQEATq6XKcyIuTZFY9JeiiKxvLnkOW1k/cFTbO+rR0TJD52an2FU6pcTx9/bS88QNj0zNcJ3CT2MY9XcvWhjBQav7wSJ4lVZHO4oiRGlWcMxmWkd5tDfZXIt9mgMmqbaR94qYcEWMLpOX0EarlNRQIDAQAB"
	// CaptureProtocol is the version of the extension and host message
	// format. Capture works while both sides agree on it.
	CaptureProtocol = 1
	DocsURL         = "https://pranjal-sb.github.io/lazyaria/guides/browser-capture.html"
	// AMOURL is the add-on page; empty until the add-on is published.
	AMOURL = ""
)

// ChromiumID is the extension ID that ChromiumKey gives.
func ChromiumID() string {
	der, err := base64.StdEncoding.DecodeString(ChromiumKey)
	if err != nil {
		panic("browser: ChromiumKey is not base64: " + err.Error())
	}
	return IDFromKey(der)
}

// IDFromKey maps the first 16 bytes of sha256(der) to the letters a..p, one
// per nibble, which is how Chromium names an extension.
func IDFromKey(der []byte) string {
	sum := sha256.Sum256(der)
	id := make([]byte, 32)
	for i, b := range sum[:16] {
		id[2*i] = 'a' + b>>4
		id[2*i+1] = 'a' + b&0xf
	}
	return string(id)
}
