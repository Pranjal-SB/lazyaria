---
title: Your first download
---

# Your first download

This page walks through the everyday commands. The links are examples:
use any HTTP, HTTPS or FTP link you like. If you would rather see your
downloads on one screen, run `lazyaria` with no command; see
[The terminal interface](../guides/terminal-interface.md).

## Add a download

```sh
lazyaria add https://example.com/files/ubuntu.iso
```

```text
added #1 ubuntu.iso
```

`add` returns at once. The download runs in the background, in the
lazyaria daemon, so you can close the terminal. Each download in the list
has a number, `#1` here. Other commands call it a job and take that
number, with or without the `#`. Numbers are never reused.

The file lands in your download folder: `~/Downloads`, or the folder your
desktop sets. Use `--dir` to pick another folder and `--out` to pick the
file name:

```sh
lazyaria add --dir ~/isos --out ubuntu-24.04.iso https://example.com/files/ubuntu.iso
```

While a download runs, it lives in a hidden `.laria` folder there, and
`ubuntu.iso.laria` points at the unfinished file. The real file appears
when the download finishes.

`add` also takes several links at once, a `.torrent` file, or a magnet
link.

## See what is running

```sh
lazyaria list
```

```text
#   STATE   DONE  SIZE       NAME
#3  active  6%    190.7 MiB  big.img
```

`list` shows the downloads that are not finished. Add `--all` to include the
finished ones:

```sh
lazyaria list --all
```

```text
#   STATE  DONE  SIZE      NAME
#2  done   100%  48.8 KiB  notes.pdf
#1  done   100%  2.9 MiB   ubuntu.iso
```

Each download also has a long ID, shown by `list --json`. Commands accept
its first characters too, as long as they match only one.

Use `lazyaria show 3` for one download in full: its files, sources, piece
map and history. `lazyaria list --limit 10` shows at most ten.

## Wait for a download

`--wait` keeps `add` running until the download is finished:

```sh
lazyaria add --wait https://example.com/files/notes.pdf
```

```text
added #2 notes.pdf
done #2 notes.pdf
```

It exits with 0 when every download finished and 1 when one failed. This
is useful in scripts; see [Use lazyaria from scripts](../guides/use-from-scripts.md).

## Pause and resume

```sh
lazyaria pause 3
```

```text
paused #3
```

```sh
lazyaria resume 3
```

```text
resumed #3
```

A resumed download carries on from where it stopped, as long as the
server supports it. Paused downloads stay paused when the daemon stops and
starts again.

## When a download fails

A failed download shows the state `error` and the reason in brackets:

```text
#   STATE   DONE  SIZE  NAME
#4  error   -     -     later.bin  (Reached max-file-not-found count=3)
```

`lazyaria resume` tries a failed download again, from where it stopped. If
the link itself expired, give it a new one with `lazyaria refresh`; see
[Refresh an expired link](../guides/refresh-an-expired-link.md). Other
errors are explained in [Troubleshooting](../reference/troubleshooting.md).

## Remove a download

```sh
lazyaria remove 3
```

```text
removed #3
undo: lazyaria undo KJY3SB2H4I2VYVUFLL4DC3QIXK
```

This takes the download off the list and keeps its file. Add
`--delete-files` to move the file to the trash as well; lazyaria never
deletes it for good:

```sh
lazyaria remove --delete-files 4
```

Unfinished downloads are renamed `name (unfinished).ext` so nothing
mistakes them for finished files. Details are in
[Where files go](../concepts/files.md#removing-a-job-and-its-files).

## Undo a remove

`remove` prints an undo command. Run it within 10 seconds:

```sh
lazyaria undo KJY3SB2H4I2VYVUFLL4DC3QIXK
```

```text
undone; jobs that were running are paused, resume them with `lazyaria resume`
```

The download comes back, and so do its files if they went to the trash. A
download that was running comes back paused. The undo window is the
`remove.undo_seconds` setting.

After the window has passed, the files are still in your trash, and you
can restore them from there.

## Adding the same link twice

lazyaria refuses a link that is already in the list, and a file name that
already exists in the folder:

```text
lazyaria add: "ubuntu.iso" is already in the list (done); add it with --force to download it again [existing job #1]
```

`--force` downloads it anyway, and saves it under a new name such as
`ubuntu.1.iso`.
See [Where files go](../concepts/files.md).

## Next

- [Refresh an expired link](../guides/refresh-an-expired-link.md)
- [All commands](../reference/commands.md)
- [All settings](../reference/settings.md)
