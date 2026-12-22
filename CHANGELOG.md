# Changelog

All notable changes to this project are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [0.4.2] - 2026-12-22

### Fixed

- On macOS, the daemon finds tools installed with Homebrew or MacPorts when a
  browser starts it. The browser extension no longer reports that aria2c was
  not found.

## [0.4.1] - 2026-12-22

### Added

- `--version` and `--help` work at the top level, and `lazyaria help <command>`
  shows that command's help.
- `--json` for `add`, `remove`, `version` and `config get`.
- `lazyaria service status`.
- `laria doctor` says so when it finds no supported browser.
- The key help in the terminal interface scrolls, and each dialog shows its
  own keys in the footer.
- The browser extension shows a "Not connected" note when lazyaria is not
  reachable, and a link to ask for support for an unsupported browser.
- New guides: Download videos and Change settings.
- The home page shows each section's finished terminal screen on phones, and
  has link preview tags and a preview image.

### Changed

- `laria doctor` no longer fails when the download folder does not exist yet,
  rows that pass no longer print a fix, and `--json` gives each row a state.
- `laria add` refuses a bad torrent, magnet or `ftp://` link, and an `--out`
  that is a path, with exit 2.
- `lazyaria version` prints the version alone; `--verbose` adds the protocol.
- `config list` hides settings that do nothing yet, and `config keys` lists the
  keys.
- `move` on a download that is not queued fails with exit 1.
- The terminal interface hides unused settings, checks folder paths when you
  save them, and says why a key does nothing. The tabs are named Browser and
  Connect.
- Space scrolls the home page again; `p` pauses its animation.
- The home page keeps its live terminal in step with fast scrolling.

### Fixed

- Pressing `R` right after `P` in the terminal interface could answer
  "Nothing to resume" while a download was paused.
- `laria service install` checks for a user session before it stops the
  running daemon.
- `laria daemon --detach` says when the daemon was already running and
  `--mode` was not applied.

## [0.4.0] - 2026-12-17

### Added

- Video page links resolve through yt-dlp, for pages whose video is a
  single file. `laria add --video <page>` forces it for a link.
- A "Download video with lazyaria" context menu item and a "Download
  this page's video" button in the toolbar popup.
- `laria doctor` rows for yt-dlp, its age and a JavaScript runtime.
- Installer flags `--with-ytdlp`, `--no-ytdlp`, `--js-runtime` and
  `--no-js-runtime`.
- The first-run screen offers the JavaScript runtime.
- Settings `video.default`, `video.ytdlp_path` and `video.js_runtime`.

### Fixed

- An expired video link repairs itself, up to three times.
- Clicking the same video page again renews its link.

## [0.3.0] - 2026-12-09

### Added

- Queue order you can change: `T` to the top, `+` and `-` one place,
  `B` to the bottom, the right-click menu, or
  `laria move <job>... top|up|down|bottom`.
- Seeding torrents no longer take one of `downloads.max_concurrent`'s
  download slots.
- Per-torrent seeding limits with `s` or
  `laria seed --ratio R --minutes M <job>`.
- Peers and trackers views in the details pane of a torrent (`v`).
- First and last pieces first (`f`, `laria first-last <job> on|off`,
  `bt.first_last_pieces`).
- Load links from a file in the add form with `ctrl+o`: a text file with
  links in any format, or a `.torrent` file.

### Changed

- Downloads wait in lazyaria's queue, not aria2's.
- Resume puts a paused download back in line instead of starting it at
  once.
- A database upgrade means an automatic rollback to 0.2 is refused.

## [0.2.4] - 2026-12-07

### Added

- The toolbar popup lists downloads that stayed in the browser, with
  the reason. The toolbar icon counts new captures, and shows `!` when
  a download was left in the browser by mistake, with a notification
  for it.

### Fixed

- Downloads behind a "checking your browser" page, or behind a form
  that redirects to the file, are captured.
- A retry after "too many requests" (HTTP 429) uses half the
  connections.
- A server with an incomplete certificate chain fails with kind `tls`
  and says so.

## [0.2.3] - 2026-12-03

### Added

- `laria desktop install|uninstall|status`: lazyaria in the app list, and
  magnet links and .torrent files open in lazyaria with a notification.
  The installer, the first-run screen and a settings tab offer it, and
  `laria doctor` checks it.
- `laria daemon stop` stops the running daemon cleanly.
- `install.sh --uninstall` also removes the desktop integration.

### Fixed

- `.torrent` files given as `file://` links with spaces or other encoded
  characters in the name.

## [0.2.2] - 2026-12-03

### Changed

- The Firefox add-on now needs Firefox 140 or newer, the first version that
  knows the `data_collection_permissions` key it declares.

### Fixed

- Refreshing a download that is just starting or finishing no longer fails
  with "cannot be paused now"; lazyaria asks aria2 again, or takes the new
  state into account.

## [0.2.1] - 2026-12-02

### Added

- Firefox and Zen. Browser capture now works there too, through the
  lazyaria add-on on addons.mozilla.org. `laria browser install` connects
  them and opens the add-on page; add it from there. Until Mozilla has
  approved the add-on, that page may not be live yet.

### Fixed

- `laria doctor` shows a hollow mark (○) for a browser that is not
  connected, instead of a tick.
- A finished download's stored credentials are removed in the same step
  that marks it done, so nothing ever sees a finished download that still
  has them.

## [0.2.0] - 2026-12-02

### Added

- Browser capture. Downloads you start in Chromium or Helium go to
  lazyaria, with the site's cookies so downloads behind a login work.
  `laria browser install` connects your browsers; restart them once.
  Chrome, Brave and Vivaldi use the same mechanism but are not tested yet.
  Firefox and Zen are coming in a later release.
  - The toolbar popup lists recent captures. "Download in the browser
    instead" hands one back, and "Never capture from <site>" leaves a site
    to the browser for good. The options page lists those sites.
  - With `capture.confirm = ask`, a capture waits in lazyaria until you
    press Start in the popup or the notification.
  - Clicking an expired link again gives a paused or failed download the
    new link.
  - Cookies are masked on the wire, never written to the log, and removed
    when the job finishes or is removed.
  - Private (incognito) downloads and downloads that start from a form
    submit stay in the browser.
  - Each release ships the extension as `lazyaria.crx`, and it updates
    with lazyaria.
- `laria browser status` and `laria browser uninstall`, and browser lines in
  `laria doctor`.
- The settings screen has a Browsers tab. It lists the browsers lazyaria
  found, says whether each is connected and why not, and `enter` connects or
  disconnects the highlighted one, as `browser install` and
  `browser uninstall` do.
- The first-run screen offers to connect your browsers when it finds one
  that is not connected. It is on by default; untick it to skip.
- The install script offers to connect your browsers when it finishes and
  there is a terminal to ask on, and otherwise prints the command to run.
  `--uninstall` disconnects them again.

### Changed

- lazyaria has a home at https://lazyaria.psbhatnagar.in, with the docs
  under `/docs/`. The install command is now
  `curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh`; the old
  address keeps working.

### Fixed

- The details pane asks the daemon for one job's details at a time, and
  asks again once if the job changed meanwhile.
- A self-update whose download fails its checksum no longer says that
  nothing was installed.

## [0.1.1] - 2026-11-29

### Added

- `ui.glyphs` has a new value, `auto`, which is now the default. It uses
  the Nerd Font icons when a Nerd Font is installed and lazyaria is not
  running over SSH, and the plain Unicode symbols otherwise. It cannot see
  which font your terminal uses; if the icons show as boxes, set
  `ui.glyphs` to `unicode`. A value you already set is kept.

### Changed

- The keys at the bottom of the terminal interface now include `,` for
  settings. When they do not fit on one line they wrap onto a second one,
  and the list gets one line shorter, instead of some keys being left out.
- The settings screen has a tab for each section of the config file,
  instead of one long list. `[` and `]` (or `shift+tab` and `tab`) move
  between the tabs, as on the main screen, and a click on a tab opens it.

## [0.1.0] - 2026-11-29

First public release. lazyaria is pre-release, so commands, keys and settings
may still change.

### Added

- A background daemon that supervises aria2. It starts with the first
  command that needs it, exits about 30 seconds after the last download
  ends, and restarts aria2 if it crashes.
- A job list stored in SQLite, with job numbers (`#1`, `#2`, ...) used by
  every command. Unfinished downloads resume after a crash or restart.
- Command line: `add` (with `--wait`, links from standard input and
  `--json` output), `list`, `pause`, `resume`, `remove`, `refresh`,
  `doctor`, `version` and `help`, with documented exit codes.
- A terminal interface, opened by running `lazyaria` with no command: live
  list with tabs, speeds, a piece map and mouse support.
- A staging folder: a download runs in a hidden `.laria` folder, moves to
  the download folder when finished, and leaves a `name.laria` link to the
  unfinished file meanwhile.
- A trash for removed downloads, with undo.
- `lazyaria refresh` to give a download a new link and keep the part it
  already has.
- Downloads over HTTP, HTTPS, FTP, SFTP, torrents and magnet links,
  through aria2.
- In the terminal interface: pause or resume everything at once, speed
  limits for all downloads or one, search across the list, open a finished
  file or its folder, copy a link or path (over SSH too, through OSC 52),
  give a download a new link, and a right-click menu.
- A settings screen (`,`) that applies most changes live, and a first-run
  screen that asks for the download folder.
- Keys can be changed in the `[keys]` table of the config file.
- Update checks and quiet automatic updates while nothing is downloading,
  verified against the release checksums, with a roll back if the new
  version fails to start. `lazyaria update` updates by hand. A What's new
  screen shows these notes after an update.
- A one-line installer for Linux and macOS.
- Prebuilt release binaries for Linux, macOS and FreeBSD.
