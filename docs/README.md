---
title: lazyaria documentation
---

# lazyaria documentation

lazyaria is a download manager for the terminal. It keeps a list of
downloads and runs them with aria2, through a small background program,
the daemon, that only runs while there is work to do.

These pages describe what works in 0.4: the terminal interface, which
`lazyaria` opens with no command, the command line that works next to it,
browser capture, and video pages.

## Getting started

- [Installation](getting-started/installation.md): install lazyaria with
  one command, or build it, and check your setup.
- [Your first download](getting-started/first-download.md): add, list,
  wait, pause, resume, remove and undo.

## Guides

One task per page.

- [The terminal interface](guides/terminal-interface.md): the download
  list, adding by paste, pausing, removing and undo, search, the mouse,
  the settings screen and changing the keys.
- [Refresh an expired link](guides/refresh-an-expired-link.md): give a
  download a new link and keep what it has.
- [Use lazyaria from scripts](guides/use-from-scripts.md): exit codes,
  `--wait`, links on standard input, JSON output.
- [Updates](guides/updates.md): how lazyaria checks for and installs a
  new version.
- [Speed limits](guides/speed-limits.md): limit one download, or all of
  them together.
- [Torrents](guides/torrents.md): seeding limits, the peer and tracker
  views, and the order of the pieces.
- [Capture downloads from your browser](guides/browser-capture.md): send
  the downloads you start in Chromium-based browsers, Firefox or Zen to
  lazyaria.
- [Download videos](guides/videos.md): download the video on a page with
  yt-dlp.
- [Change settings](guides/settings.md): set, reset and edit settings,
  and which value wins.
- [Open magnet links and torrents with lazyaria](guides/desktop.md): the
  app-list entry and the magnet and `.torrent` handlers.

## Concepts

How lazyaria works, and why.

- [The daemon](concepts/the-daemon.md): the program that starts when you
  need it and stops when you do not.
- [Where files go](concepts/files.md): the download folder, unfinished
  downloads, names that are taken, removing files and undo.
- [The queue](concepts/the-queue.md): how downloads wait, what takes a
  slot, and how to change the order.
- [The engine](concepts/the-engine.md): how lazyaria uses aria2.
- [How lazyaria compares](comparison.md): other download managers, and
  what lazyaria does not do yet.

## Reference

- [Commands](reference/commands.md): every command and flag (generated).
- [Keys](reference/keys.md): every key of the terminal interface
  (generated).
- [Settings](reference/settings.md): every setting and its default
  (generated).
- [Exit codes](reference/exit-codes.md)
- [Files and paths](reference/files-and-paths.md): where lazyaria keeps its
  config, data, log and socket.
- [Troubleshooting](reference/troubleshooting.md): common errors and what
  to do about them.
