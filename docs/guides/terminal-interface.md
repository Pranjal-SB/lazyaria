---
title: The terminal interface
parent: Guides
nav_order: 1
---

# The terminal interface

`lazyaria` with no command opens a screen with your downloads on it. It
shows the same list the commands work on, and the commands keep working
next to it, in another terminal or in a script.

## Open it

```sh
lazyaria
```

If you set up the short name `laria` (see
[Installation](../getting-started/installation.md)), `laria` opens it too.

It needs a terminal. Run from a script or a pipe, `lazyaria` with no
command prints its usage and exits with 2, as before. The daemon starts by
itself if it is not running.

To leave, press `q`. Your downloads keep going in the daemon, and
lazyaria prints how many continue, for example:

```text
2 downloads continue in the background; run lazyaria to come back.
```

## The screen

The top line shows the total download and upload speed, a small graph of
the last minute, about how long until everything running is finished, and
whether aria2 is ready.

Below it are tabs, each with a count:

- **Downloading**: what is downloading right now. The interface opens here.
- **Waiting**: queued, paused, or waiting to try again.
- **Finished**: done, and torrents that are still seeding.
- **Problems**: downloads that failed. This tab only appears when
  something failed; the bottom line then says how many, and that `4`
  shows them.

Press `1` to `4` to pick a tab, or `[` and `]` (or `tab` and
`shift+tab`) to go left and right. `j` and `k`, or the arrow keys, move
through the list. Each tab remembers what you had selected.

Each download takes two lines. The first has a status icon, the job
number (`#14`, on wide terminals), the name and the size. The second has
a progress bar, the percentage, the speed and the time left, or a word
that says what is going on, such as `paused`, `retrying` or
`link expired`. Every state has an icon and a word, so nothing depends on
colour alone.

The bottom of the screen shows keys: what the selected download allows,
then `,` for settings, `?` for every key and `q` to quit. A key you moved
in `[keys]` shows there as you bound it. When the keys do not fit on one
line they take two, and the list gets one line shorter. On a terminal
too narrow for two lines, the least used keys are left out; `?` still
lists them all.

### Details

On a terminal at least 100 columns wide, the details of the selected
download sit to the right of the list: where it is saved, where it comes
from, a map of which pieces are done, its connections or peers, a
torrent's files, and what happened to it so far. On a narrower terminal,
`enter` opens the details under the list and closes them again. Below
80 by 24, rows shrink to one line and details are hidden.

`J` and `K` scroll the details when they do not fit; the mouse wheel
does too.

## Add a download

Paste a link anywhere on the screen. lazyaria picks out every link in
what you pasted (web links, magnet links and paths of `.torrent` files)
and opens the add form with them filled in. You can also press `a` to
open an empty form.

The form has the link, the folder to save to, an optional file name and
**Start paused**. Several links go in the link field separated by spaces;
each becomes its own download, and the file name is then left out.

| Key | In the form |
|---|---|
| `tab`, `shift+tab` | next and previous field |
| `space` | tick **Start paused** |
| `enter` | add |
| `esc` | close the form |

When a link is already in the list, the form says so and offers
**Download again**, **Show it** (select the one you have) or **Cancel**.
The other links are added either way. A link that cannot be added stays
in the field with the reason, so you can fix it and press `enter` again;
the ones that were added are not added twice.

`ctrl+o` loads links from a file. The file can be a text file with links
in any format, or a `.torrent` file; its links go into the link field.

## Pause and resume

`space` pauses the selected download, or resumes it when it is paused or
failed. The keys at the bottom of the screen only offer what the selected
download allows.

`P` pauses every download and `R` resumes them all. If aria2 has stopped
and could not start again by itself, `R` also restarts it. `S` stops
seeding the selected torrent; it then counts as finished.

## The queue

Waiting downloads start in queue order. `T` moves the selected waiting
download to the top, `+` and `-` move it one place, and `B` puts it at
the bottom; the right-click menu has the same items. See
[The queue](../concepts/the-queue.md).

## Torrents

`s` sets when the selected torrent stops seeding, `f` turns first and
last pieces first on or off, and `v` switches the details between a
torrent's info, peers and trackers. See [Torrents](torrents.md).

## Remove a download

`x` or `delete` asks how to remove the selected download:

- **Remove from list** takes it off the list and leaves its file where it
  is. This button is selected when the question opens, so `enter` never
  deletes a file.
- **Delete files → Trash** also moves its files to the trash, the same
  way as `lazyaria remove --delete-files` (see
  [Where files go](../concepts/files.md)).
- **Cancel** does nothing.

`←` and `→` (or `tab`) choose, `enter` confirms, `esc` cancels.

After a remove, the bottom line says `Removed <name>  u undo` for a few
seconds. `u` brings the download back, and its files too if they went to
the trash. How long the note stays is `ui.toast_seconds`.

## Speed limits

`l` sets a speed limit for the selected download, and `L` one for all
downloads together. Type a size per second, such as `500K` or `2M`;
`0` or an empty field means no limit. The limit of a download stays with
it, and the one for all downloads is saved as a setting. See
[Speed limits](speed-limits.md).

## Find a download

`/` opens a search field in place of the tabs. Type part of a name or a
link, and the list shows every download that matches, finished ones and
old ones included. `enter` moves to the list, where the usual keys work
on the results, and `esc` goes back to the tabs.

## Open, copy and refresh

- `o` opens a finished file with `ui.open_command` (`xdg-open` by
  default). A file that could run a program, such as a script, is not
  run: lazyaria opens its folder instead and says so.
- `O` opens the download's folder, with `ui.open_folder_command` if you
  set one.
- `y` copies the download's link, without any user name or password in
  it. `Y` copies where the file is saved.
- `r` gives a download that has not finished a new link, for example
  when the old one expired. It keeps what was already downloaded. See
  [Refresh an expired link](refresh-an-expired-link.md).

`ui.clipboard` picks how lazyaria copies. With `auto`, the default, it
uses `wl-copy` on Wayland and `xclip` on X11. When neither is there, or
over SSH, it sends the text to the terminal with an OSC 52 escape
sequence, and a terminal that supports it puts the text on your own
machine's clipboard. Some terminals ask first or need it turned on.
To stop lazyaria from sending OSC 52, set `ui.clipboard` to `wl-copy` or
`xclip`, or to `off` to turn copying off:

```sh
lazyaria config set ui.clipboard off
```

## The mouse

Click a download to select it, a tab to open it, or a key at the bottom
to run it. Buttons in the remove question and the add form can be
clicked. The wheel moves through the list, or scrolls the details when
the pointer is over them. Every mouse action also has a key.

Right-click a download to open a menu of what you can do with it, such
as pause, open, copy or set a limit. Each item shows its key. A double
click opens a finished file, like `o`; on any other download it opens
the details, so a double click never stops or removes anything.
`ui.double_click_ms` sets how fast the two clicks must be.

While lazyaria uses the mouse, the terminal does not select text on its
own. Hold `Shift` while you drag to select text as usual.

`ui.mouse` sets what the mouse does: `all` (the default, which also
highlights what is under the pointer), `cell`, or `off`.

## Looks

lazyaria uses the 16 colours of your terminal's theme, so it follows a
light or dark theme by itself. With `NO_COLOR` set it uses no colours.

`ui.glyphs` picks the symbols:

- `auto` (the default) uses `nerd` when a Nerd Font is installed on this
  machine and lazyaria is not running over SSH, and `unicode` otherwise.
  It looks for the font with `fc-list` once, the first time it is needed;
  restart to pick up a newly installed font. It cannot see which font your terminal actually
  uses, so if a Nerd Font is installed but your terminal uses another
  font, the icons show as empty boxes; pick `unicode` then.
- `unicode` works with every common monospace font.
- `ascii` uses plain characters, for consoles that lack the others.
  lazyaria also uses it when `TERM` is `dumb`, whatever `ui.glyphs` says.
- `nerd` uses icons from a [Nerd Font](https://www.nerdfonts.com/). Turn
  it on only if your terminal uses one; otherwise the icons show as
  empty boxes.

```sh
lazyaria config set ui.glyphs unicode
```

## The settings screen

`,` opens the settings screen, with every setting, its value and where
the value comes from. It has a tab for each section of the config file,
such as `downloads`, `limits` and `ui`. `[` and `]` (or `shift+tab` and
`tab`) go to the previous and next tab, the same keys as on the main
screen, and a click on a tab opens it too. When the tabs do not fit, the
ones next to the open tab show, and `…` stands for the others.

`↑` and `↓` choose a setting in the tab. `enter` changes it:
it flips a switch, steps to the next choice, or opens a field to type a
value in. `space` also flips a switch, and `←` and `→` step through
choices. `backspace` undoes a change, so the setting goes back to the
config file or the default. `esc` closes the screen.

The daemon checks each value and saves it, as `lazyaria config set`
does, so a value it refuses shows the reason under the setting. A
setting that only applies after the daemon restarts is marked. Key
bindings and colours are not on the screen; change them in the config
file with `lazyaria config edit`.

The last tab, `browsers`, lists the browsers lazyaria found and whether
each one is connected to it. `enter` connects the chosen
browser or disconnects it, and a click on a row selects it; click the
selected row to do the same. A browser installed as a Flatpak or Snap
cannot be connected, so `enter` does nothing on it.

## The first-run screen

The first time you open the interface, it shows a few choices: the
download folder, whether to check for updates and install them by
itself, starting with your login, connecting your browsers, the mouse
and the glyphs. The browser choice only shows when a browser is found
that is not connected yet. Each is set
to what works for most people, so `enter` alone starts. `tab` moves
between the choices, `space` changes one, and `esc` skips the screen
and keeps the defaults. It does not come back on its own; change the
same things later with `,` or `lazyaria setup`.

## Change the keys

Every key in [Keys](../reference/keys.md) can be moved to another key in
the `[keys]` table of the config file. For example, to quit with `Q`:

```toml
[keys]
quit = ["Q"]
```

The list replaces that action's keys. A key bound to two actions shows
as a note when the interface starts, and `lazyaria doctor` reports it.
`ctrl+c` always quits and `esc` always closes. Keys inside forms, the
menu and the settings screen stay as they are; only the settings
screen's tabs follow `next_tab` and `prev_tab`.

## Settings

These settings change the interface. A change made with
`lazyaria config set`, `lazyaria config edit` or the settings screen
reaches an open interface at once.

| Setting | What it does |
|---|---|
| `ui.mouse` | `all`, `cell` or `off` |
| `ui.glyphs` | `auto`, `unicode`, `ascii` or `nerd` |
| `ui.units` | sizes in 1024 steps (`iec`, KiB) or 1000 steps (`si`, kB) |
| `ui.wide_breakpoint` | columns from which details sit next to the list |
| `ui.details_position` | `auto`, `right`, `bottom` or `hidden` |
| `ui.details_width_percent` | width of the details beside the list |
| `ui.paste_detection` | `false` stops a paste from opening the add form |
| `ui.toast_seconds` | how long notes such as `Removed ...` stay |
| `ui.sparkline_seconds` | how much speed history the top graph shows |
| `ui.osc_links` | the folder in the details is a clickable link |
| `ui.clipboard` | how `y` and `Y` copy: `auto`, `osc52`, `wl-copy`, `xclip` or `off` |
| `ui.open_command` | the program `o` opens a file with |
| `ui.open_folder_command` | the program `O` opens a folder with |
| `ui.double_click_ms` | how fast a double click must be |
| `ui.window_title` | `false` leaves the terminal's title alone |

All settings are in [Settings](../reference/settings.md), and every key
is in [Keys](../reference/keys.md). `?` lists the keys on screen.
