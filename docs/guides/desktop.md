---
title: Open magnet links and torrents with lazyaria
parent: Guides
nav_order: 7
---

# Open magnet links and torrents with lazyaria

The desktop integration does two things:

- It adds lazyaria to your app list. The entry opens lazyaria in a
  terminal.
- It makes lazyaria the app that opens magnet links and `.torrent`
  files. Click a magnet link in a browser, or open a `.torrent` file in
  your file manager, and the download is added to lazyaria. A
  notification says "Added to lazyaria" and shows the name, with any
  query and login details removed from the link.

If `capture.confirm` is `ask`, or `downloads.start_paused` is `true`, the
download is added paused instead. The notification then says "Waiting in
lazyaria"; open lazyaria and start it from there. See
[Settings](../reference/settings.md#downloads).

If lazyaria already has the link, what happens depends on
`reliability.duplicates`. With `skip`, the notification says "Already in
lazyaria". With the default `ask`, the link is not added and the
notification "lazyaria could not add this link" says it is already in the
list. With `allow`, a second copy is added. If a link cannot be added for
another reason, the notification says why.

## Turn it on

```sh
laria desktop install
```

This sets up both parts. To set up one, name it:

```sh
laria desktop install app
laria desktop install links
```

You can also turn it on from the first-run screen, from the `desktop`
tab of the settings screen, or when the install script asks at the end.

## Check it

```sh
laria desktop status
```

It shows each part with a mark and, when something is wrong, how to fix
it. `laria desktop status --json` prints the same for scripts, and
`laria doctor` has one row for each part. A part that is not set up, or a
links entry that another app has taken over, is shown as a hollow mark
(○) and does not make `doctor` fail. An entry that runs a program that is
gone is shown as a failure; run `laria desktop install` again to fix it.

## Turn it off

```sh
laria desktop uninstall
```

`laria desktop uninstall links` gives the links back to the app that had
them before lazyaria took them, as long as that app is still installed.
If you have picked another app for them
since, lazyaria leaves that choice alone. It then removes its own files.
`laria desktop uninstall app` removes only the app list entry.

## What you need

- Linux or FreeBSD. On other systems the command says it is not supported.
- `xdg-utils` (`xdg-mime`) to make lazyaria the handler for links. Without
  it the entry is written but lazyaria does not become the default, and
  `laria desktop status` says so.
- `notify-send` is optional. Without it links are still added, with no
  notification.

The files lazyaria writes are listed in
[Files and paths](../reference/files-and-paths.md#desktop-integration).
For the commands and their exit codes, see
[Commands](../reference/commands.md#desktop) and
[Exit codes](../reference/exit-codes.md).
