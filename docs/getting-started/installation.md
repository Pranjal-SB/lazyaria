---
title: Installation
---

# Installation

Install lazyaria with one command:

```sh
curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh
```

The script downloads the release for your system from GitHub, checks it
against `checksums.txt`, and puts `lazyaria` and the short name `laria` in
`~/.local/bin`. It needs no root and never edits your shell startup files;
if `~/.local/bin` is not on your `PATH`, it prints the line to add.

If aria2 is missing, the script asks before installing it with your
package manager (using `sudo`), and otherwise prints the command. yt-dlp
and a JavaScript runtime are optional: they let lazyaria download video
pages from sites such as YouTube (see [Download videos](../guides/videos.md)).
The script asks only when it makes sense and never runs a third-party
install script.

Builds exist for Linux (amd64, arm64), macOS (amd64, arm64) and FreeBSD
(amd64).

At the end, the script offers to connect your browsers so their downloads
go to lazyaria. It asks only when it finds a browser it can connect and a
terminal is there to answer. The default is yes on a first install and no
on an update. Without a terminal it prints the command to run instead:
`lazyaria browser install`. See
[Capture downloads from your browser](../guides/browser-capture.md).

Options go after `sh -s --`:

```sh
curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh -s -- --version 0.4.0
```

| Option | What it does |
|---|---|
| `--version X` | install version X, not the latest (`LAZYARIA_VERSION`) |
| `--bin-dir DIR` | install into DIR, not `~/.local/bin` (`LAZYARIA_BIN_DIR`) |
| `--no-laria` | do not add `laria` (`LAZYARIA_NO_LARIA=1`) |
| `--with-aria2` | install aria2 if it is missing, without asking |
| `--no-aria2` | never install aria2 and never ask |
| `--with-ytdlp` | install yt-dlp, which downloads video pages, if it is missing, without asking |
| `--no-ytdlp` | never install yt-dlp and never ask |
| `--js-runtime R` | install the JavaScript runtime R (`deno`, `node` or `quickjs`) if it is missing, without asking; `none` never asks |
| `--no-js-runtime` | same as `--js-runtime none` |
| `--uninstall` | remove `lazyaria`, `laria` and the install record |
| `--help` | list the options |

An existing `laria` that is not a link to lazyaria is left alone. To
upgrade, run the same command again, or run `lazyaria update`. A copy the
script installed also updates itself (see [Updates](../guides/updates.md)).

To remove lazyaria, run `curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh -s -- --uninstall`.
Your settings, download list and logs stay, and the command prints where
they are.

If the docs site is down, the same script is in the repository:

```sh
curl -fsSL https://raw.githubusercontent.com/Pranjal-SB/lazyaria/master/install.sh | sh
```

### Other ways to install

- **mise:** `mise use -g github:Pranjal-SB/lazyaria`
- **Go:** `go install github.com/Pranjal-SB/lazyaria@latest` (needs Go
  1.27 or newer; it reports the version it was installed at)
- **By hand** from a release, or **from source**: see below.

These do not add `laria` or check for aria2. Add the link yourself if you
want it (`ln -s lazyaria "$(dirname "$(command -v lazyaria)")/laria"`),
and install aria2 as shown next.

## What you need

- **Linux.** lazyaria is developed and tested on Linux. It also compiles
  for macOS and FreeBSD, but nobody tests it there yet. Windows is not
  supported.
- **aria2 1.35 or newer.** aria2 is the program that does the downloading
  (see [The engine](../concepts/the-engine.md)). lazyaria is developed
  against aria2 1.37. It looks for `aria2c` on your `PATH`. The install
  script offers to install it when it is missing, so you only need to do
  it yourself with the other install methods.
- **Go 1.27 or newer**, optional: only to build from source or use
  `go install`.

To install aria2 yourself, use your package manager:

| System | Command |
|---|---|
| Arch | `sudo pacman -S aria2` |
| Debian, Ubuntu | `sudo apt install aria2` |
| Fedora | `sudo dnf install aria2` |
| openSUSE | `sudo zypper install aria2` |
| Alpine | `sudo apk add aria2` |
| macOS (Homebrew) | `brew install aria2` |
| FreeBSD | `sudo pkg install aria2` |

Check the version:

```sh
aria2c --version | head -1
```

```text
aria2 version 1.37.0
```

## Install from a release

Releases have binaries for Linux (amd64, arm64), macOS (amd64, arm64) and
FreeBSD (amd64). Download the tarball for your platform and `checksums.txt`
from the [releases page](https://github.com/Pranjal-SB/lazyaria/releases).
The tarball is named `lazyaria_<os>_<arch>.tar.gz`, for example
`lazyaria_linux_amd64.tar.gz`.

Verify it and unpack it:

```sh
sha256sum --ignore-missing -c checksums.txt
tar xzf lazyaria_linux_amd64.tar.gz lazyaria
```

On macOS use `shasum -a 256 -c checksums.txt` in place of `sha256sum`. On
FreeBSD, compare the output of `sha256 <file>` with `checksums.txt`.

Put the binary on your `PATH` and, if you like, add the short name:

```sh
install -D -m 755 lazyaria ~/.local/bin/lazyaria
ln -s lazyaria ~/.local/bin/laria
```

aria2 must be installed too (see above). A release binary reports the
release version from `lazyaria version`.

## Build from source

```sh
git clone https://github.com/Pranjal-SB/lazyaria.git
cd lazyaria
go build -o lazyaria .
```

Put the binary somewhere on your `PATH`, for example:

```sh
install -D -m 755 lazyaria ~/.local/bin/lazyaria
```

If you like a shorter name, add `laria` as a link to the same binary. It
works the same, and its messages say `laria`:

```sh
ln -s lazyaria ~/.local/bin/laria
```

Check that it runs:

```sh
lazyaria version
```

```text
lazyaria dev (protocol 1)
```

A build from source reports its version as `dev`.

## Check your setup

`lazyaria doctor` checks aria2, the folders lazyaria uses, the download
directory and a few other things. Each line that fails comes with a fix.

```sh
lazyaria doctor
```

```text
✓ aria2c        aria2 1.37.0 at /usr/bin/aria2c
✓ runtime dir   /run/user/1000/lazyaria
✓ socket        no socket at /run/user/1000/lazyaria/lazyaria.sock (daemon not running)
✓ daemon        not running; it starts when a client needs it
✓ database      not created yet; the daemon creates /home/you/.local/state/lazyaria/lazyaria.db
✓ download dir  /home/you/Downloads, writable, 120.4 GiB free, ext4
...
```

`doctor` exits with 1 when any check fails, so you can use it in a script.

There is nothing to start by hand. The first command that needs the
daemon starts it. See [The daemon](../concepts/the-daemon.md).

## Next

[Your first download](first-download.md), or run `lazyaria` with no
command to open [the terminal interface](../guides/terminal-interface.md).
