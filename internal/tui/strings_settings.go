package tui

// The settings screen and live reload.
const (
	fmtReloadFailed = "Could not read the new settings: %v"

	helpSettings         = "change settings"
	titleSettings        = "Settings"
	textNotSet           = "not set"
	textRestartTag       = "(restart)"
	fmtRestartNote       = "Applies after the daemon restarts: run %s daemon stop, it starts again when needed."
	fmtSettingKey        = "Setting: %s"
	textSettingsKeys     = "↑ ↓ choose   enter edit   backspace reset to default   esc close"
	fmtSettingsTabKeys   = "%s switch section   "
	textSettingsEditKeys = "enter save   esc cancel"
	fmtSettingsKeysNote  = "Keys and colors: edit with %s config edit"

	fmtNoFolder  = "Folder does not exist: %s"
	fmtNotFolder = "Not a folder: %s"
	fmtNoFile    = "File does not exist: %s"
	fmtNoProgram = "Program not found: %s"
)

// sectionLabels are the tab names for the daemon's section names.
var sectionLabels = map[string]string{
	"downloads": "Downloads", "limits": "Limits", "network": "Network", "retry": "Retries",
	"bt": "Torrents", "daemon": "Daemon", "engine": "aria2", "reliability": "Safety",
	"remove": "Remove", "privacy": "Privacy", "history": "History", "ui": "Interface",
	"capture": "Browser capture", "video": "Video", "updates": "Updates", "log": "Log",
	"advanced": "Advanced", tabBrowsers: "Browsers", tabDesktop: "Desktop",
}

// settingLabels are plain names for the settings whose key is hard to read.
var settingLabels = map[string]string{
	"downloads.split":                  "Connections per file",
	"downloads.min_split_size":         "Smallest piece to split",
	"downloads.lowest_speed_limit":     "Slowest speed allowed",
	"downloads.marker":                 "Marker for unfinished files",
	"retry.backoff_base":               "First retry delay",
	"retry.backoff_factor":             "Retry delay growth",
	"retry.backoff_max_attempts":       "Most automatic retries",
	"engine.crash_loop_exits":          "Crashes before giving up",
	"engine.crash_loop_window":         "Crash counting window",
	"engine.restart_max_backoff":       "Longest restart wait",
	"engine.auto_save_interval":        "Session save interval",
	"engine.aria2_extra_args":          "Extra aria2 options",
	"reliability.disk_margin_percent":  "Free space margin (%)",
	"reliability.unmounted_guard":      "Refuse missing mounts",
	"reliability.inhibit_sleep":        "Stay awake while downloading",
	"advanced.sentinel_interval":       "Idle check interval",
	"advanced.poll_interval":           "Check interval while open",
	"advanced.progress_hz":             "Progress updates per second",
	"privacy.stamp_origin_xattr":       "Record where files came from",
	"history.purge_removed_after_days": "Purge removed after (days)",
	"bt.first_last_pieces":             "First and last pieces first",
	"bt.enable_peer_exchange":          "Peer exchange",
	"ui.osc_links":                     "Clickable links",
	"ui.wide_breakpoint":               "Wide layout from (columns)",
}
