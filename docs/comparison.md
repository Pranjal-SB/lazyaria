---
title: How lazyaria compares
---

# How lazyaria compares

Several good download managers exist. Here is how lazyaria relates to the
ones people ask about most, and what it does not do yet.

## Other tools

- **Plain `aria2c`.** lazyaria runs aria2 for you, so the downloading
  itself is the same. On its own, aria2c is lighter and gives you every
  option, but you look after its session file, its remote-control
  interface and its file naming yourself. If you only need one download
  now and then, `aria2c <link>` is enough.
- **Motrix.** A graphical desktop app, also built on aria2. Choose it if
  you want windows and buttons. lazyaria is for the terminal and for
  machines without a desktop.
- **Internet Download Manager (IDM).** A paid Windows app with its own
  engine, deep browser integration and video capture. lazyaria runs on
  Linux, captures downloads from Chromium-based browsers, Firefox and
  Zen, and downloads video pages that hold a single file (through
  yt-dlp). Streamed and split audio and video pages are not supported yet.
- **Surge.** A terminal download manager written in Go, with its own HTTP
  engine, a terminal interface and a browser extension. lazyaria also has
  a browser extension, and adds torrents and magnet links through aria2.
  lazyaria's own command line is built for scripts as much as for people.

## What lazyaria does not do yet

- Video pages work only when the video is one plain file. Streamed video,
  playlists and separate audio and video streams are not supported yet.
- There is no graphical app, and no Windows support. macOS and FreeBSD
  builds exist, but nobody tests them yet.
- There are prebuilt binaries and an install script, but no distribution
  packages yet.
- It cannot be controlled over the network. The daemon only listens on a
  local socket that only your user can open.

## Speed

lazyaria uses aria2's transfer code, so it is as fast as aria2 with the
same options, including the same limit of 16 connections per server. See
[The engine](concepts/the-engine.md).
