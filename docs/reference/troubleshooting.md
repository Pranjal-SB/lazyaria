---
title: Troubleshooting
parent: Reference
nav_order: 6
---

# Troubleshooting

## Start with doctor

```sh
lazyaria doctor
```

`doctor` checks aria2, the runtime folder, the socket, the daemon, the
database, the download folder and a few other things. Each failing line
(`✗`) is followed by a `fix:` line that says what to do. It does not start
the daemon. `lazyaria logs` shows the daemon's log.

The rest of this page lists the messages you are most likely to see.

## The daemon

**`cannot reach the lazyaria daemon; run `lazyaria doctor``** (exit code 3)

No daemon answered, and none could be started. The text after it gives
the reason. The usual ones:

- aria2 is missing or too old. The message then ends with
  `aria2c not found at "aria2c": install aria2 (...)`. Install aria2 1.35
  or newer, or point `engine.aria2c_path` at it.
- `daemon.auto_start` is `false` (or `LAZYARIA_DAEMON_AUTO_START=false`)
  and no daemon is running. Start one with `lazyaria daemon --detach`.
- A socket file is left over from a daemon that was killed. `doctor` says
  `no daemon is listening; remove the stale socket <path>`. Remove that
  file.

**`... is served by uid 1001, not you; refusing to use it`**

The socket belongs to another user. lazyaria never talks to another
user's daemon. Pick another `advanced.socket_path`, or find out why that
socket is in your folder.

**`socket dir ... must be a directory owned by you with mode 0700`**

The runtime folder has loose permissions. Run the `chmod 700` the message
shows, or remove the folder; the daemon creates it again.

**`the connection to the daemon dropped during this command, so it may or may not have taken effect; check with `lazyaria list` ...`** (exit code 1)

The daemon went away while it handled a command that changes something,
for example because it crashed or was stopped. Check with `lazyaria list`
before you run the command again. For `add`, the message starts with the
link it was about. See
[Use lazyaria from scripts](../guides/use-from-scripts.md#if-the-connection-drops).

**`not sent, add them again: <links>`** (exit code 1)

`add` lost the daemon and could not reach it again, so it did not send
these links. Add them again once `lazyaria doctor` shows the daemon is
fine.

## aria2

**`aria2c not found at "aria2c"`** or **`aria2c 1.34.0 is too old; need ≥ 1.35.0`**

Install or upgrade aria2 (see [Installation](../getting-started/installation.md)),
or set `engine.aria2c_path` to the binary you want.

**`doctor` shows `engine failed`**

aria2 kept crashing, and the daemon stopped restarting it. Look at
`lazyaria logs` and `aria2.log` in the state folder (see
[Files and paths](files-and-paths.md)). Once you fixed the cause, run:

```sh
lazyaria doctor --restart-engine
```

## Adding downloads

**`"ubuntu.iso" is already in the list (done); add it with --force to download it again`** (exit code 4)

The link is already a job. Use `--force` to download it again under a new
name. See [Where files go](../concepts/files.md).

**`.../notes.pdf already exists; add it with --force to download it again, or choose another name`** (exit code 4)

A file with that name is in the folder. Use `--force` for a numbered name,
or `--out` to choose one.

**`not enough free space in /home/you/Downloads: need ... bytes, ... free`** (exit code 4)

Free some space, or use `--dir` to download somewhere else.

**`"nope" is not a link or a .torrent file`** (exit code 2)

`add` takes links with a scheme (`https://...`, `ftp://...`,
`magnet:...`), paths to `.torrent` files, or `-` to read links from
standard input.

## Refresh

**`torrents and magnets cannot be refreshed; refresh takes an http(s), ftp or sftp link`** (exit code 2)

Refresh replaces a web or FTP link. Torrents and magnet links have no link
that expires.

**`the new link is not a valid URL under 8 KiB; paste the full download link`** (exit code 2)

The new link is cut off or is not a link. Copy the whole link again, and
put it in single quotes on the command line.

**`the download is already complete; there is nothing to refresh`** (exit code 2)

The job is finished. There is nothing left to download.

**`refreshing the link works for HTTP and FTP downloads only, not torrents`** (exit code 2)

The job is a torrent or magnet download. It has no link that expires.

**`the job was removed; add the link again`** (exit code 2)

Run `lazyaria add` with the link to download it again.

## Job numbers and IDs

**`no job #99; see `lazyaria list --all``** (exit code 2)

No job has that number. `lazyaria list` shows the numbers of the jobs that
are not finished, and `lazyaria list --all` the finished ones too.
Removed jobs are not listed, and their numbers are not used again.

**`"#x1" is not a job number; give one like #14`** (exit code 2)

A job is named by its number, `14` or `#14`. Anything with a `#` must be
a number from 1 up.

**`id prefix "01M7" matches 4 jobs, give more characters`**

A command can also take the first characters of a job's long ID, which
`lazyaria list --json` shows. IDs created close together start the same;
give more of the ID, or use the job number.

**`no job id starts with "..."`**

The job does not exist, or it was removed. Removed jobs are not listed.

## Failed downloads

A failed job has the state `error` in `lazyaria list`, with aria2's message
in brackets. `lazyaria list --json` adds a short `error_kind`.

| What you see | What it means | What to do |
|---|---|---|
| `status=403` or `status=410`, kind `link-expired` | The link stopped working. | Get a new link and run `lazyaria refresh`. See [Refresh an expired link](../guides/refresh-an-expired-link.md). |
| `Reached max-file-not-found count=3`, kind `not-found` | The server says the file does not exist. | Check the link. |
| kind `rate-limited` | The server said "too many requests" (HTTP 429). | Nothing: lazyaria retries later by itself, a few times, each time with half the connections. |
| `SSL/TLS handshake failure`, kind `tls` | The server's certificate could not be checked; most often the server leaves out part of its certificate chain (browsers fetch the missing part, aria2 does not). | Download it in the browser, or tell the site owner. |
| `Invalid range header` | The server ignored the request to continue from the middle, so the download cannot resume. | Remove the job with `--delete-files` and add the link again, or use another server. |
| kind `disk-full` | The disk filled up. lazyaria paused the other downloads to the same folder. | Free some space, then `lazyaria resume` them. |
| `... is missing or on a different drive; mount it and retry`, kind `dir-missing` | The drive the download was writing to is not mounted. | Mount it, then `lazyaria resume` the job. |
| `the download finished in ... but moving it into ... failed`, kind `publish-failed` | The download is complete in its `.laria` folder, but moving it into the download folder failed. The message gives the reason, for example missing permissions. | Fix the folder, then `lazyaria resume` the job. It does not download again. |
| `... has too little space to copy it there`, kind `no_space` | The download is complete, but it has to be copied into the download folder (another file system) and there is not enough room. | Free some space, then `lazyaria resume` the job. |
| `the download finished but produced no files`, kind `empty` | aria2 reported the download complete without writing a file. A metalink with invalid file names does this. | Check the link. |
| `started by an older lazyaria; its file is untouched in ...`, kind `legacy` | The download was started by a lazyaria version from before `.laria` folders and is not continued. | Add the link again. The old unfinished file is still in the download folder; delete it if you do not need it. |

`lazyaria resume` on a failed job tries it again from where it stopped.

## Remove and undo

**`the undo has expired: undo works for 10 seconds after a remove (remove.undo_seconds)...`** (exit code 1)

The undo came too late. To get the job back, add its link again with
`lazyaria add`. Files moved to the trash are still in the trash; restore
them from there. Raise `remove.undo_seconds` for a longer window.

**`no undo with that token: check that you copied all of it; tokens also end when the daemon restarts...`** (exit code 1)

The daemon does not know the token: it was mistyped, or the daemon has
restarted since the remove, which ends every token. Check that you copied
the whole token. Otherwise add the link again with `lazyaria add`.

**`kept <folder>: cannot tell which files are this torrent's`**

You removed a torrent with `--delete-files`, but lazyaria could not tell
which files in its folder belong to it. This happens, for example, with a
finished magnet link that aria2 no longer knows. The job is removed; the
folder and everything in it are left alone. Delete what you do not want
yourself.

**`no trash is available for ...; the files are untouched and the job was kept`**

lazyaria found no trash folder it can use on that disk, and it never
deletes files for real. Run `remove` without `--delete-files`, then move or
delete the file yourself.

**`... already exists; move it aside and retry (the trashed copy is ...)`**

Undo cannot put a file back because something else now has its name. Move
that file away and run the same undo command again, within the window.

## Settings

**`unknown setting "..." (run `lazyaria config list` to see all keys)`**

Check the spelling against [Settings](settings.md).

**`downloads.max_concurrent: invalid value 0, allowed 1 or more; default "5"`**

The value is out of range or of the wrong type. The message names the
allowed values and the default.

**`downloads.max_concurrent from LAZYARIA_DOWNLOADS_MAX_CONCURRENT: expected a whole number; default "5"`** (exit code 2)

An environment variable holds a bad value. Every command fails until you
fix or unset it. A bad value in the config file also exits with 2.

**`config .../config.toml: toml: line 2: ... (run `lazyaria config path` to find the file)`** (exit code 2)

The config file is not valid TOML. The message gives the line. `lazyaria
config path` still works and prints where the file is.

**A setting I changed has no effect**

Settings marked *restart* in [Settings](settings.md) take effect the next
time the daemon starts. `lazyaria config set` says so when it saves one.
If you edited `config.toml` with your own editor, see
[The daemon](../concepts/the-daemon.md#settings-and-the-daemon).

## Browser capture

See [Capture downloads from your browser](../guides/browser-capture.md).
`laria browser status` shows which of these applies.

**`restart <browser> to finish`**

The extension is set up, but the browser has not loaded it yet. Quit the
browser completely and start it again.

**`not connected`**

Run `laria browser install`, then restart the browser. For Firefox and
Zen, add the add-on from the page that opens; they need no restart.

**`the add-on is not installed yet`** (Firefox, Zen)

The helper file is in place but the add-on is not. Open
<https://addons.mozilla.org/firefox/addon/lazyaria/> in that browser and
add it. If no page opened, open that address in the browser yourself.

**The popup says Firefox needs your permission**

Firefox keeps the add-on from reading your sites until you allow it.
Open the toolbar popup and press "Allow lazyaria on all sites". Without
it, captures fail.

**`you removed the extension`**

You removed the extension in the browser, so `install` does not add it
again by itself. Open the browser's extensions page, turn on Developer
mode, and drop the file that `status` names onto it.

**`the extension is turned off`**

Turn it on in the browser's extensions page. In Firefox and Zen, the
state reads `the add-on is turned off`; turn it on at `about:addons`.

**`the host manifest is missing`, `the extension file is missing`, or
another broken state**

Something `install` wrote was moved or deleted, for example after
you moved or reinstalled lazyaria. Run `laria browser install` again.

**`native messaging is blocked for Flatpak and Snap browsers`**

Those browsers cannot talk to lazyaria. Install the browser from your
distribution's packages.

**`this is a development build, which has no signed extension`**

A build you made yourself has no extension file, and the extension must
be signed with the release key. Download `lazyaria.crx` from a release
and run `laria browser install --crx FILE`.

**A download in the browser does nothing in lazyaria**

Check that the toolbar switch says "Capture on", that the site is not in
the "Never capture from" list on the options page, and that the window
is not a private one. Private windows are never captured. With
`capture.confirm` set to `ask` (or `downloads.start_paused` on), the job
waits paused for you to start it.

**A download fails with a 403 or a login page**

The link works once, or only with something the browser has and
lazyaria does not. Use "Never capture from <host>" to let the browser
download it. See [One-time links](../guides/browser-capture.md#one-time-links).

## Other

**A file named `<name>.laria` is in the download folder**

It is the marker of a download that is still running: a symbolic link to
the unfinished file in the hidden `.laria` folder. It goes away when the
download finishes. Deleting it does not affect the download, and it comes
back while the download runs. A marker
that is left after a crash, pointing at nothing, is removed the next time
the daemon starts. `downloads.marker` turns markers off. See
[Where files go](../concepts/files.md#unfinished-downloads).

**Syncthing copies unfinished downloads to my other devices**

Syncthing syncs hidden folders such as `.laria`. Add a line `.laria` to
the `.stignore` file of the synced folder.

**A seeding torrent's file changed, or its space did not come back**

While a torrent seeds, its files in the download folder are the same
files on disk as the ones aria2 uploads from. Editing one in place
changes what is uploaded. Deleting the files from the download folder
stops the seeding and frees the space; deleting only some files in a
torrent's folder does not. See [Where files go](../concepts/files.md#torrents).

**`list` shows old progress**

When no client is watching closely, the daemon asks aria2 for progress
every 15 seconds (`advanced.sentinel_interval`). The `DONE` column of
`lazyaria list` can be that far behind.

**The machine went to sleep during a download**

`doctor` shows whether logind is there. Without systemd-logind or
elogind, lazyaria cannot keep the machine awake.

**`no log at ... yet`**

The daemon has not run yet. If it runs as a systemd service, its log is in
the journal: `journalctl --user -u lazyaria`.
