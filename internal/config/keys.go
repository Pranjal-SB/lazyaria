package config

// KeyActions are the terminal interface's actions that the [keys] table
// can rebind, in the order the interface lists them. When two bindings
// claim one key, the action earlier here keeps it. The interface's tests
// keep this list equal to its key table.
var KeyActions = []string{
	"down", "up", "top", "bottom", "page_up", "page_down",
	"tab_1", "tab_2", "tab_3", "tab_4", "next_tab", "prev_tab",
	"details", "details_down", "details_up", "details_view",
	"add", "filter", "pause_resume", "remove",
	"pause_all", "resume_all", "stop_seeding", "refresh",
	"open", "open_folder", "copy_link", "copy_path", "limit", "global_limit", "seed_limits", "first_last",
	"move_top", "move_up", "move_down", "move_bottom",
	"undo", "settings", "whats_new", "help", "quit",
}
