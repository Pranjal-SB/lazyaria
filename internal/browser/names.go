// Package browser holds what lazyaria shares with its browser extension:
// the names both sides agree on, and the native messaging wire shapes.
package browser

import (
	"encoding/base64"

	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

// These names are final. Each lives here once; extension/src/names.js is
// generated from them by go generate, and every manifest is built from them
// at run or build time.
const (
	HostName = "in.psbhatnagar.lazyaria"
	// DesktopAppID and DesktopLinksID are the desktop entry file names;
	// IconName is the icon theme name of the app icon.
	DesktopAppID   = HostName + ".desktop"
	DesktopLinksID = HostName + ".links.desktop"
	IconName       = HostName
	GeckoID        = "lazyaria@psbhatnagar.in"
	// ChromiumKey is the base64 DER public key of the extension's signing
	// key. It fixes the Chromium extension ID.
	ChromiumKey = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAw/e/fersHlSrnMDmwekGOFot/cZM04APKBOFZIo9DTzXYzROJsUDDH+t1c7Csjli+jh8vzlgctW+gRLjWn/HUaGRk0vtlowNh2m+T1ntjg5wc6F+wG4ElLTc/zwK4PxjqqcOYZsjuhVTnlQbuXPaOcOq6XpuSBJ1MZnBJEtLwbgcdoLYqH9XkJ0Y1wFJ3qtCHZH6E4T6zbX+ZPUXwLiigwKGpUkAl7k+5QcyBhoCy0sKda9tizYjmRyZkfaKEFscbbtUJ2TW8Venh9l10IkU7hmLUegp13ez+U1gTBCincldrOzLsTPs8lhn3PsKOLav3IGFm5f3vy34RaTxEnC9lwIDAQAB"
	// CaptureProtocol is the version of the extension and host message
	// format. Capture works while both sides agree on it.
	CaptureProtocol = 1
	DocsURL         = "https://lazyaria.psbhatnagar.in/docs/guides/browser-capture/"
	IssuesURL       = "https://github.com/Pranjal-SB/lazyaria/issues"
	// AMOURL is the add-on page on addons.mozilla.org (Firefox and Zen).
	AMOURL = "https://addons.mozilla.org/firefox/addon/lazyaria/"
)

// ChromiumID is the extension ID that ChromiumKey gives.
func ChromiumID() string {
	der, err := base64.StdEncoding.DecodeString(ChromiumKey)
	if err != nil {
		panic("browser: ChromiumKey is not base64: " + err.Error())
	}
	return crx.IDFromKey(der)
}
