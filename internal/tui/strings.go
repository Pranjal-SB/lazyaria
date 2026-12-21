package tui

import "github.com/Pranjal-SB/lazyaria/internal/store"

// Every user-facing string of the TUI lives here, so a translation
// catalogue can replace them in one place.
const (
	textApp          = "lazyaria"
	textConnecting   = "connecting"
	textReconnecting = "reconnecting"
	textStopped      = "stopped"
	textEngine       = "aria2"
	textEngineOK     = "ok"
	fmtStoppedNote   = "lazyaria was stopped. Press any key to start it again, or %s to quit."
	fmtDoctor        = "%v; run `%s doctor` to see what is wrong"
	fmtNoteOne       = "1 download continues in the background; run %s to come back."
	fmtNoteMany      = "%d downloads continue in the background; run %s to come back."
	fmtSpeed         = "%s/s"
	fmtFinishAll     = "about %s to finish all"
	fmtLeft          = "%s left"
	fmtOf            = "%s of %s"
	fmtPercent       = "%d%%"
	fmtFinishedAgo   = "finished %s"
	fmtAgo           = "%s ago"
	textJustNow      = "just now"
	fmtNum           = "#%d"
	fmtChipFailed    = "%d failed (press 4)"
	textTooSmall     = "Make the terminal larger to see details"

	tabDownloading = "Downloading"
	tabWaiting     = "Waiting"
	tabFinished    = "Finished"
	tabProblems    = "Problems"
	titleDetails   = "Details"

	headSavedTo     = "Saved to"
	headFrom        = "Downloaded from"
	headPieces      = "Pieces"
	headConnections = "Connections"
	headFiles       = "Files"
	headHistory     = "What happened"
	textHistoryFail = "failed"
	fmtServerError  = "The server answered with error %s."
	fmtFailedWhy    = "%s: %s"
	legendDone      = "done"
	legendNow       = "now"
	legendNotYet    = "to do"
	fmtConnOne      = "1 connection"
	fmtConnMany     = "%d connections"
	fmtPeerOne      = "1 peer"
	fmtPeerMany     = "%d peers"
	fmtMoreFiles    = "and %d more"

	emptyDownloading = "Nothing downloading."
	emptyWaiting     = "Nothing waiting."
	emptyFinished    = "Finished downloads show up here."
	fmtEmptyFinished = "Press %s to add one."
	emptyProblems    = "No problems. Failed downloads show up here."
	emptyAddKey      = "a"
	fmtEmptyAdd      = "Paste a link or press %s to add one."
	emptyBackKey     = "1"
	fmtEmptyBack     = "Press %s to see what is downloading."
	emptyKeepGoing   = "Downloads keep going after you quit."

	hintAdd      = "add"
	hintPause    = "pause"
	hintResume   = "resume"
	hintRemove   = "remove"
	hintDetails  = "details"
	hintSettings = "settings"
	hintHelp     = "keys"
	hintQuit     = "quit"

	hintCloseDetails = "close"
)

// errorReasons say a failed download's error kind in plain words.
var errorReasons = map[string]string{
	"link-expired": "The link has expired. Press r to give it a new one.",
	"not-found":    "The server does not have this file (404).",
	"rate-limited": "The server asked to slow down (too many requests).",
	"disk-full":    "The disk is full.",
	"auth":         "The server wants a login.",
	"network":      "The network connection failed.",
	"exists":       "A file with this name already exists.",
	"dir-missing":  "The download folder is missing.",
	"server-busy":  "The server is busy.",
	"tls":          "The secure connection failed.",
	"http-unknown": "The server did not answer. Press r to give it a new link.",
}

// historyWords say a history event's kind in plain words.
var historyWords = map[string]string{
	"added":            "added",
	"captured":         "sent from your browser",
	"readded":          "started again",
	"trashed-existing": "old file moved to the Trash",
}

// movedWords say where a queue move went.
var movedWords = map[string]string{"top": "moved to the top", "up": "moved up", "down": "moved down", "bottom": "moved to the bottom"}

// errorShort name an error kind in a history line.
var errorShort = map[string]string{
	"link-expired": "link expired", "not-found": "not found", "rate-limited": "rate limited",
	"disk-full": "disk full", "auth": "login needed", "network": "network error",
	"exists": "file exists", "dir-missing": "folder missing", "server-busy": "server busy", "tls": "secure connection failed",
}

// stateNames say a state the way the list does.
var stateNames = map[store.State]string{store.Active: "downloading", store.Queued: "waiting", store.RetryWait: "retrying"}

// Help, dialogs and toasts.
const (
	helpDown     = "move down"
	helpUp       = "move up"
	helpTop      = "go to the first download"
	helpBottom   = "go to the last download"
	helpPageUp   = "move a page up"
	helpPageDown = "move a page down"
	helpTab1     = "show what is downloading"
	helpTab2     = "show what is waiting"
	helpTab3     = "show finished downloads"
	helpTab4     = "show problems, when there are some"
	helpNextTab  = "next tab"
	helpPrevTab  = "previous tab"
	helpDetails  = "show or hide details when narrow"
	helpDetDown  = "scroll details down"
	helpDetUp    = "scroll details up"
	helpToggle   = "pause or resume"
	helpRemove   = "remove from the list"
	helpUndo     = "undo the last remove, briefly"
	helpHelp     = "show or hide these keys"
	helpQuit     = "quit; downloads keep going"

	titleHelp          = "Keys"
	textShiftSelect    = "Hold Shift to select text in your terminal."
	textHelpScroll     = "↑ ↓ more"
	textHelpKeys       = "esc close"
	textHelpScrollKeys = "↑ ↓ scroll   esc close"
	titleRemove        = "Remove"
	fmtRemoveQ         = "Remove %s?"
	btnKeep            = "Remove from list"
	btnTrash           = "Remove and trash files"
	btnCancel          = "Cancel"
	textRemoveKeys     = "← → choose   enter confirm   esc cancel"
	fmtRemoved         = "Removed %s"
	fmtRestored        = "Put back %s"
	hintUndo           = "undo"
	textNothingUndo    = "Nothing to undo"
)

// The add form.
const (
	helpAdd          = "add a download"
	titleAdd         = "Add a download"
	labelLink        = "Link"
	placeLink        = "paste one or more links, separated by spaces"
	labelLinksFile   = "Links file"
	placeLinksFile   = "a text file with links, or a .torrent file"
	textLinksFileKey = "ctrl+o  load links from a file"
	fmtLinksLoaded   = "Added %d links from %s"
	fmtLinksFileRead = "Could not read %s: %v"
	fmtLinksFileGone = "No such file: %s"
	fmtLinksFilePerm = "Not allowed to read %s"
	fmtLinksFileBig  = "%s is larger than 4 MiB; that is not a list of links"
	textNotAFile     = "not a regular file"
	fmtLinksFileNone = "No links found in %s"
	labelSaveTo      = "Save to"
	labelFileName    = "File name"
	placeFileName    = "optional; the server's name when empty"
	textNameOneLink  = "only for a single link"
	labelStartPaused = "Start paused"
	btnAdd           = "Add"
	btnAgain         = "Download again"
	btnShow          = "Show it"
	fmtDuplicate     = "Already in the list as #%d (%s)."
	textNotLinks     = "That does not look like a link. Paste a web link, a magnet link or a .torrent file."
	fmtFileThere     = "%s is already there."
	fmtNoSpace       = "Not enough space in %s: needs %s, %s free."
	fmtAdded         = "Added #%d %s"
	fmtAddedMany     = "Added %d downloads"
	textNoLinks      = "No links in the pasted text"
	textAddKeys      = "enter add   tab next   esc cancel"
	textAddKeysFile  = "enter add   tab next   ctrl+o links file   esc cancel"
	textAddListKeys  = "space tick   ↑ ↓ choose   tab next   enter add   esc cancel"
	textAddFileKeys  = "enter load   esc back"
	textAddBusyKeys  = "adding...   esc cancel"
	textDupKeys      = "← → choose   enter confirm   esc cancel"
	textPromptKeys   = "enter set   tab next   esc cancel"
	textNotConnected = "Not connected to the daemon yet; try again in a moment"
	fmtSkippedMany   = "%d already in the list"
	fmtFailedMany    = "%d links were not added. The first: %s"
	fmtUnsureOne     = "%s may have been added; the daemon was slow to answer. Check the list before adding it again"
	fmtUnsureMany    = "%d links may have been added; the daemon was slow to answer. Check the list before adding them again"
)
