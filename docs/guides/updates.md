---
title: Updates
parent: Guides
nav_order: 4
---

# Updates

lazyaria looks for a new version once a day and, if the install script
put it on your machine, installs it by itself while nothing is
downloading. Every other install gets a notice with the command that
updates it.

## What is checked, and what is sent

The daemon checks about a minute after it starts and then every 24 hours.
It asks GitHub for the latest release: one request to
`https://github.com/Pranjal-SB/lazyaria/releases/latest`, read without
following the redirect, since the version is in the address it points to.
If that does not work it asks the GitHub API for the same thing.

The request carries the User-Agent `lazyaria/<version>` and nothing else:
no ID, no settings, no list of downloads. GitHub sees your IP address, as
it does for any request.

The release notes on the What's new screen are fetched only when you open
that screen. An installed update downloads the release archive and its
`checksums.txt` from the same release.

A development build (version `dev`) never checks and never updates.

## Turn it off

```sh
lazyaria config set updates.auto false    # keep the notice, never install by itself
lazyaria config set updates.check false   # no checks at all
```

Both apply at once. With `updates.check` off, lazyaria makes no update
requests unless you run `lazyaria update`.

## Check by hand

```sh
lazyaria update
```

This checks now. If lazyaria may update itself (see below), it installs
the new version at once, even while downloads run, and moves the running
daemon to it in place, so downloads keep going. Otherwise it prints the
command that updates your copy. `lazyaria version` mentions a newer
version when the last check found one.

## When lazyaria installs an update itself

All of these must hold:

- `updates.auto` is on (for `lazyaria update`, this one does not matter);
- the binary is a release build;
- the install script installed it: its record,
  `~/.local/share/lazyaria/install.json`, names this same file;
- you can write to the folder the binary is in.

Then, once no download is running, queued or waiting to retry, the daemon:

1. downloads the archive for your system and `checksums.txt`, and stops
   if the checksum does not match or is missing;
2. unpacks the new binary next to the old one and runs `lazyaria version`
   with it, which must print the new version;
3. keeps the old binary as `lazyaria.old` and moves the new one into
   place in one step;
4. restarts itself on the new binary in place. aria2 and seeding
   torrents keep running.

The checksum proves the download arrived whole. It does not prove who
made it, since it comes from the same release.

Installs from Homebrew, the AUR, `go install` or by hand are never
replaced. The notice tells you to run `brew upgrade lazyaria`, your AUR
helper, `go install github.com/Pranjal-SB/lazyaria@latest`, or the install
script again.

## In the terminal interface

A dim line at the bottom right says `↑ v0.2.0 available · n what's new`,
or `updated to v0.2.0 · n what's new` after an update. Press `n` for the
What's new screen: the changes in the version you run, and, when a newer
one is out, its release notes. The first time you open lazyaria after an
update, it shows the notice once.

A terminal interface that was open during an update keeps running the old
version until you quit and start it again.

## If an update goes wrong

If the switch to the new binary fails, or the new daemon fails twice in a
row before it has run for a minute, lazyaria puts `lazyaria.old` back,
records that version, and never installs it again. If a new version cannot
run at all, the step that runs `lazyaria version` stops it before anything
is replaced.

There is one exception. If the new version has already upgraded the
job database, the old version could not open it, so lazyaria keeps the
new version and says why in the log (`lazyaria logs`).

To go back by hand:

```sh
mv ~/.local/bin/lazyaria.old ~/.local/bin/lazyaria
```
