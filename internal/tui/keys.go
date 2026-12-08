package tui

import "slices"

// Actions a key can run.
const (
	actDown     = "down"
	actUp       = "up"
	actTop      = "top"
	actBottom   = "bottom"
	actPageUp   = "page_up"
	actPageDown = "page_down"
	actTab1     = "tab_1"
	actTab2     = "tab_2"
	actTab3     = "tab_3"
	actTab4     = "tab_4"
	actNextTab  = "next_tab"
	actPrevTab  = "prev_tab"
	actDetails  = "details"
	actToggle   = "pause_resume"
	actRemove   = "remove"
	actUndo     = "undo"
	actHelp     = "help"
	actAdd      = "add"
	actDetDown  = "details_down"
	actDetUp    = "details_up"
	actDetView  = "details_view"
	actQuit     = "quit"
	actFilter   = "filter"
	actSettings = "settings"
	actWhatsNew = "whats_new"

	actPauseAll    = "pause_all"
	actResumeAll   = "resume_all"
	actStopSeeding = "stop_seeding"
	actRefresh     = "refresh"
	actOpen        = "open"
	actOpenFolder  = "open_folder"
	actCopyLink    = "copy_link"
	actCopyPath    = "copy_path"
	actLimit       = "limit"
	actGlobalLimit = "global_limit"
	actSeedLimits  = "seed_limits"
	actFirstLast   = "first_last"
	actMoveTop     = "move_top"
	actMoveUp      = "move_up"
	actMoveDown    = "move_down"
	actMoveBottom  = "move_bottom"
)

// keyDef binds keys to an action. The table is the one place keys live:
// the key handler, the footer and the help read it, through keymap,
// which applies the [keys] bindings. A new action is a new row here and
// a new name in config.KeyActions.
type keyDef struct {
	action string
	keys   []string // as tea.KeyPressMsg.String() names them
	help   string
}

var keyTable = []keyDef{
	{actDown, []string{"j", "down"}, helpDown},
	{actUp, []string{"k", "up"}, helpUp},
	{actTop, []string{"g", "home"}, helpTop},
	{actBottom, []string{"G", "end"}, helpBottom},
	{actPageUp, []string{"pgup", "ctrl+u"}, helpPageUp},
	{actPageDown, []string{"pgdown", "ctrl+d"}, helpPageDown},
	{actTab1, []string{"1"}, helpTab1},
	{actTab2, []string{"2"}, helpTab2},
	{actTab3, []string{"3"}, helpTab3},
	{actTab4, []string{"4"}, helpTab4},
	{actNextTab, []string{"]", "tab"}, helpNextTab},
	{actPrevTab, []string{"[", "shift+tab"}, helpPrevTab},
	{actDetails, []string{"enter"}, helpDetails},
	{actDetDown, []string{"J"}, helpDetDown},
	{actDetUp, []string{"K"}, helpDetUp},
	{actDetView, []string{"v"}, helpDetView},
	{actAdd, []string{"a"}, helpAdd},
	{actFilter, []string{"/"}, helpFilter},
	{actToggle, []string{"space"}, helpToggle},
	{actRemove, []string{"x", "delete"}, helpRemove},
	{actPauseAll, []string{"P"}, helpPauseAll},
	{actResumeAll, []string{"R"}, helpResumeAll},
	{actStopSeeding, []string{"S"}, helpStopSeeding},
	{actRefresh, []string{"r"}, helpRefresh},
	{actOpen, []string{"o"}, helpOpen},
	{actOpenFolder, []string{"O"}, helpOpenFolder},
	{actCopyLink, []string{"y"}, helpCopyLink},
	{actCopyPath, []string{"Y"}, helpCopyPath},
	{actLimit, []string{"l"}, helpLimit},
	{actGlobalLimit, []string{"L"}, helpGlobalLimit},
	{actSeedLimits, []string{"s"}, helpSeedLimits},
	{actFirstLast, []string{"f"}, helpFirstLast},
	{actMoveTop, []string{"T"}, helpMoveTop},
	{actMoveUp, []string{"+"}, helpMoveUp},
	{actMoveDown, []string{"-"}, helpMoveDown},
	{actMoveBottom, []string{"B"}, helpMoveBottom},
	{actUndo, []string{"u"}, helpUndo},
	{actSettings, []string{","}, helpSettings},
	{actWhatsNew, []string{"n"}, helpWhatsNew},
	{actHelp, []string{"?"}, helpHelp},
	{actQuit, []string{"q", "ctrl+c"}, helpQuit},
}

// KeyDoc is one line of the key reference: the keys, the action they run
// and what it does.
type KeyDoc struct {
	Keys         []string
	Action, Help string
}

// KeyHelp is the default key table, for the generated key reference.
func KeyHelp() []KeyDoc {
	out := make([]KeyDoc, len(keyTable))
	for i, d := range keyTable {
		out[i] = KeyDoc{Keys: slices.Clone(d.keys), Action: d.action, Help: d.help}
	}
	return out
}
