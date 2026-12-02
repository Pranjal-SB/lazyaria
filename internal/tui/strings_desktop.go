package tui

import "github.com/Pranjal-SB/lazyaria/internal/desktop"

// The Desktop tab of the settings screen, and the desktop step of the
// first-run screen.
const (
	tabDesktop = "desktop"

	textNoDesktop   = "Nothing to set up here."
	textDesktopKeys = "↑ ↓ choose   enter turn on or off   esc close"
	textDesktopBusy = "working..."

	stateDeskInstalled    = "in your app list"
	stateDeskDefault      = "lazyaria opens them"
	stateDeskNotDefault   = "another app opens them"
	stateDeskNotInstalled = "off"
	stateDeskBroken       = "broken"

	textDeskAppOn    = "lazyaria is in your app list"
	textDeskAppOff   = "lazyaria is out of your app list"
	textDeskLinksOn  = "magnet links and .torrent files now open in lazyaria"
	textDeskLinksOff = "magnet links and .torrent files open in your previous app again"

	labelDeskApp   = "Add lazyaria to your app list"
	noteDeskApp    = "opens it in a terminal"
	labelDeskLinks = "Open magnet links and .torrent files"
	noteDeskLinks  = "with lazyaria; turning it off gives them back"
)

// deskNames are the row names, by part.
var deskNames = map[desktop.Part]string{
	desktop.App:   "app entry",
	desktop.Links: "magnet and .torrent links",
}

var deskStates = map[desktop.State]string{
	desktop.Installed:    stateDeskInstalled,
	desktop.Default:      stateDeskDefault,
	desktop.NotDefault:   stateDeskNotDefault,
	desktop.NotInstalled: stateDeskNotInstalled,
	desktop.Broken:       stateDeskBroken,
}

var deskToasts = map[desktop.Part][2]string{ // on, off
	desktop.App:   {textDeskAppOn, textDeskAppOff},
	desktop.Links: {textDeskLinksOn, textDeskLinksOff},
}
