# lazyaria

A download manager for the terminal, built on aria2.
Home page and docs: [lazyaria.psbhatnagar.in](https://lazyaria.psbhatnagar.in).

> **Status: 0.4.** The terminal interface, the command line, the queue,
> torrents, browser capture and video pages described here work.

![The terminal interface: adding a download, a speed limit, search and the settings screen](docs/demo.gif)

## Highlights

- **A terminal interface and a command line over the same downloads.**
  `lazyaria` opens a live list with tabs, speeds, a piece map and mouse
  support; every command works next to it, from any terminal or script.
- **Nothing runs when nothing downloads.** The daemon, a small background
  program, starts with the first command that needs it and exits about 30
  seconds after the last download ends. There is no service to set up.
- **Unfinished downloads stay out of the way.** A download runs in a
  hidden `.laria` folder and appears in the download folder when it is
  finished. Meanwhile a `name.laria` link points at the unfinished file.
- **Refresh an expired link.** When a download link stops working halfway,
  `lazyaria refresh` gives the download a new link and keeps the part it
  already has.
- **Capture from your browser.** An extension for Chromium-based browsers,
  Firefox and Zen sends your downloads to lazyaria, cookies included.
- **Survives crashes.** The download list lives in a database. If aria2 or
  the daemon stops, the next command picks the downloads up again.
- **Made for scripts.** Clear exit codes, `add --wait`, links from standard
  input and `--json` output.
- **One tool for everything aria2 does:** HTTP, HTTPS, FTP, SFTP, torrents
  and magnet links, plus video pages through yt-dlp.

`lazyaria doctor` checks your setup and prints a fix for each problem it
finds.

## Install

```sh
curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh
```

The script installs `lazyaria` and the short name `laria` to
`~/.local/bin`, checks the download's checksum, and offers to install
aria2 (1.35 or newer) if it is missing. Builds exist for Linux, macOS and
FreeBSD, but only Linux is tested. [Installation](docs/getting-started/installation.md)
covers the options and the other ways: mise, `go install`, a release
tarball, or source.

## Quick start

Give `laria` a link, a magnet or a `.torrent` file to download it:

```sh
laria https://example.com/files/ubuntu.iso
```

`laria` is the short name the installer adds for `lazyaria`. Run it with no
command to open the terminal interface. Paste a link, or press `a`, to add
a download. Quitting leaves the downloads running. See
[The terminal interface](docs/guides/terminal-interface.md).

The same works with the full commands:

```sh
lazyaria add https://example.com/files/ubuntu.iso
```

```text
added #1 ubuntu.iso
```

```sh
lazyaria list
```

```text
#   STATE   DONE  SIZE  NAME
#1  active  -     -     ubuntu.iso
```

Pause, resume and remove take the download's number:

```sh
lazyaria pause 1
lazyaria resume 1
lazyaria remove 1
```

Wait for a download in a script; the exit code is 0 when it finished and
1 when it failed:

```sh
lazyaria add --wait https://example.com/files/notes.pdf
```

To download the video on a page, add `--video` (see
[Download videos](docs/guides/videos.md)). To change a setting, see
[Change settings](docs/guides/settings.md). To start lazyaria at login, see
[Keep it running](docs/concepts/the-daemon.md#keep-it-running).

More in [Your first download](docs/getting-started/first-download.md).

## Coming next

- Pages that stream a video in pieces, playlists, and video and audio kept
  in separate files. Pages whose video is a single file work today.
- Scheduled downloads, named queues and themes.

## Documentation

The [documentation](docs/README.md) covers installing, the terminal
interface, scripting, videos, settings, browser capture, torrents and a
full command, key and settings reference. `lazyaria help` lists every
command.

## Contributing

lazyaria is young, so expect things to move before 1.0. Bug reports and ideas
are welcome as issues. Please open an issue before a large change. See
[CONTRIBUTING.md](CONTRIBUTING.md). To report a security problem, see
[SECURITY.md](SECURITY.md).

To work on the code, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Video downloads

Video downloads use yt-dlp. Only download what you have the right to.
Some sites forbid downloading, and lazyaria does not bypass DRM. See
[Download videos](docs/guides/videos.md).

## Licence

lazyaria is licensed under the [Apache License 2.0](LICENSE). See
[NOTICE](NOTICE).
