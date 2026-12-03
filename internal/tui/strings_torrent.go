package tui

// Torrent features: seeding limits, the peers and trackers views.
const (
	helpSeedLimits    = "set when a torrent stops seeding"
	menuSeedLimits    = "Seeding limits"
	fmtSeedTitle      = "Seeding limits of #%d %s"
	labelSeedRatio    = "Share ratio"
	labelSeedMinutes  = "Minutes"
	btnSetSeed        = "Set"
	textSeedHint      = "Seeding stops at whichever comes first. Minutes 0 means no seeding, ratio 0 no ratio target. Changing them reconnects the torrent's peers."
	fmtSeedSet        = "%s: seeding limits set"
	fmtSeedBoth       = "seeds for %s min or to ratio %s"
	fmtSeedMinutes    = "seeds for %s min"
	textNoSeeding     = "does not seed"
	fmtSeedBadRatio   = "%q is not a share ratio; use a number like 1.5"
	fmtSeedBadMinutes = "%q is not a number of minutes; use a whole number like 30"

	helpDetView       = "switch the details pane: info, peers, trackers"
	tabDetInfo        = "info"
	fmtTabDetPeers    = "peers %d"
	fmtTabDetTrackers = "trackers %d"
	textNoPeers       = "No peers connected. Peers show while the torrent runs."
	textUnknownClient = "unknown"
	textSeedMark      = "seed"
	fmtPeerLine       = "%s  %s%s"
	fmtPeerStats      = "  %s  ↓%s ↑%s"
	fmtTier           = "tier %d"
	textDHTOn         = "DHT on"
	textDHTOff        = "DHT off"
	textTrackersNote  = "aria2 reports no per-tracker status, only the list."
)
