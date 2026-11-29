package tui

// The Browsers tab of the settings screen, and the browser step of the
// first-run screen.
const (
	tabBrowsers = "browsers" // named like the other tabs, after what it holds

	textNoBrowsers       = "No supported browser found."
	textBrowsersKeys     = "↑ ↓ choose   enter connect or disconnect   esc close"
	textBrowsersBusy     = "working..."
	textBrowserUntested  = "(untested)"
	textBrowserNotNeeded = "nothing to change here"

	stateConnected    = "connected"
	stateRestart      = "restart to finish"
	stateDisabled     = "turned off"
	stateRemoved      = "removed by you"
	stateNotConnected = "not connected"
	statePending      = "add-on not published yet"
	stateBroken       = "broken"
	stateUnsupported  = "not supported (Flatpak/Snap)"

	fmtBrowserRestart = "Restart %s to finish"
	fmtBrowserOff     = "%s is no longer connected"
)
