package tui

// The Browsers tab of the settings screen, and the browser step of the
// first-run screen.
const (
	tabBrowsers = "browsers" // named like the other tabs, after what it holds

	fmtNameList          = "%s and %s"
	fmtNoBrowsers        = "No supported browser found. lazyaria works with %s, installed normally (not Flatpak or Snap)."
	textBrowsersKeys     = "↑ ↓ choose   enter connect or disconnect   esc close"
	textBrowsersBusy     = "working..."
	textBrowserUntested  = "(untested)"
	textBrowserNotNeeded = "nothing to change here"

	stateConnected    = "connected"
	stateRestart      = "restart to finish"
	stateDisabled     = "turned off"
	stateRemoved      = "removed by you"
	stateNotConnected = "not connected"
	statePending      = "add-on not added yet"
	stateBroken       = "broken"
	stateUnsupported  = "not supported (Flatpak/Snap)"

	fmtBrowserRestart = "Restart %s to finish"
	fmtBrowserOff     = "%s is no longer connected"
)
