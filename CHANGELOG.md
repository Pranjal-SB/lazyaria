# Changelog

All notable changes to this project are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- Browser capture: `laria browser install` connects Chromium and Helium, and
  downloads you start there go to lazyaria. Each release ships the extension
  as `lazyaria.crx`. See the browser capture guide. Downloads that start from
  a form submit stay in the browser.
- The settings screen has a Browsers tab. It lists the browsers lazyaria
  found, says whether each is connected and why not, and `enter` connects or
  disconnects the highlighted one, as `browser install` and
  `browser uninstall` do.
- The first-run screen offers to connect your browsers when it finds one
  that is not connected. It is on by default; untick it to skip.
- The install script offers to connect your browsers when it finishes and
  there is a terminal to ask on, and otherwise prints the command to run.
  `--uninstall` disconnects them again.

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
