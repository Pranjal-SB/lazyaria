---
title: Capture downloads from your browser
parent: Guides
nav_order: 7
---

# Capture downloads from your browser

With browser capture, a download you start in your browser goes to
lazyaria instead. It shows up in the list like any other job, and the
browser keeps nothing of it.

## Connect your browser

```sh
laria browser install
```

The command finds the supported browsers on your machine and connects
each one. Then restart the browser: it loads the extension when it
starts. To connect only one, name it, for example
`laria browser install chromium`.

Firefox and Zen get their extension from the add-on page on
addons.mozilla.org instead: `laria browser install firefox` (or `zen`)
writes the helper file and opens
<https://addons.mozilla.org/firefox/addon/lazyaria/> in that browser.
Add the add-on there; no restart is needed. If the toolbar popup says
"Firefox needs your permission to read cookies, so lazyaria can fetch
what your browser may download.", press "Allow lazyaria on all sites".

The extension talks to lazyaria through a small helper that the browser
starts itself (`lazyaria nm-host`). The helper has a few narrow
commands and cannot do anything else with your downloads. The install
script offers to run `laria browser install` when it finishes, and the
Browsers tab of the settings screen does the same for one browser at a
time.

## What happens to a download

When you click a download, the extension holds it back and tells
lazyaria. A notification says "Sent to lazyaria". Click "Download in the
browser instead" on it to undo this: lazyaria drops the job and the
browser downloads the file itself.

The toolbar icon shows a green count of new captures, and an orange
`!` when a download was left in the browser by mistake. Opening the
popup clears the count and the `!`.

If no notification appears, check that your desktop is not in a
do-not-disturb mode: it hides them, and the icon still counts. If the
popup says "Notifications are off for lazyaria in this browser", allow
notifications for the extension in the browser's settings.

To make lazyaria sit between the click and the download, set
`capture.confirm` to `ask`:

```sh
laria config set capture.confirm ask
```

The job is then added paused. A notification titled "Waiting for you in
lazyaria" has a "Start" button, and the toolbar popup offers "Start" and
"Not now". "Not now" only closes the offer: the job stays paused in
lazyaria. The default is `never`: the download starts at once. Setting
`downloads.start_paused` to `true` also sends captures to this ask
mode. See [Settings](../reference/settings.md#capture).

If you click a download again that lazyaria already has from the same
site, and that job came from the browser, is paused, has failed or waits
to retry, and has the same file name and a known, matching size,
lazyaria gives that job the new link and carries on with the part it
already has, as [refresh](refresh-an-expired-link.md) does. Any other
repeat is reported as already in lazyaria, with a "Download again"
button.

## What the browser sends

For the final link of the download, the extension sends the link, the
page it came from (the referer), the browser's user agent and the
cookies that browser would send to that link. Sites that need a login
or a session then let lazyaria download the file.

lazyaria treats the cookies as secrets: they are masked on the wire and
never written to the log. They are deleted from the database when the
job finishes, is removed, or is undone. A failed job keeps them, so it
can be refreshed and resumed.

One risk is left. If the server of the final link redirects to another
host, aria2 sends the cookies to that host too. Use "Never capture
from <host>" for a site you do not trust to redirect only to servers you
trust.

## Let the browser download it

- On the toolbar popup, a recent download has "Never capture from
  <host>". From then on, the browser downloads files from that host
  itself.
- The toolbar popup has a switch, "Capture on" or "Capture off", for all
  sites.
- The options page lists the sites you added, each with a
  Remove button.

Some things are never captured: downloads in a private (incognito)
window, and downloads that are not an HTTP, HTTPS or FTP link, such as
a `blob:` link.

A download that is the answer to a form stays in the browser and works
there as usual. lazyaria can only fetch it again with a plain request,
which loses the form data, so it does not take it. A form that only
leads on to a file, as a "checking your browser" page does, is captured.

## When a download stays in the browser

Sometimes a download stays in the browser. The toolbar popup lists it
with the reason, on a line like `left in browser: lazyaria did not answer`.

- `started before lazyaria saw it`: the download began before the
  extension could hold it. Click the link again to have lazyaria take it.
- `the file is the answer to a form`: lazyaria can only fetch it with a
  plain request, which loses the form data.
- `lazyaria did not answer`: lazyaria did not reply to the extension.
  Check that lazyaria runs, then click the link again.
- `no access to this site`: the extension cannot read this site. In
  Firefox, allow lazyaria on all sites, as described above.
- `lazyaria could not take it`: lazyaria refused the download, for
  example because the link is not one it downloads.
- `the browser did not show it to lazyaria`: the browser started the
  download in a way the extension did not see.

A missed download also gives a "Left in the browser" notification and
the `!` on the toolbar icon.

Capture switched off, a private window and a site on the never list
leave no row in the popup: you chose to keep those downloads in the
browser.

## Video pages

On a page that holds a video, right-click and pick "Download video with
lazyaria", or open the toolbar popup and press "Download this page's
video". The extension sends the page to lazyaria, and lazyaria asks
yt-dlp for the file behind it. The job then shows up in the list like
any other.

This works for pages whose video is one plain file. When it is not, for
example when the video comes as separate audio and video streams,
lazyaria says "this page needs the video module, planned for a later
release" and adds nothing. Clicking the same page again gives the
existing job a fresh link.

yt-dlp must be installed. `laria doctor` checks that it is there and
how old it is. YouTube also needs a JavaScript runtime: Deno 2.3 or
newer, Node 22 or newer, or QuickJS 2025-04-26 or newer. `laria doctor`
lists the runtime it found. See [Settings](../reference/settings.md#video)
for `video.default`, `video.ytdlp_path` and `video.js_runtime`.

Only download what you have the right to. Some sites forbid downloading
in their terms, and lazyaria does not bypass DRM.

## One-time links

Some links work once. If lazyaria fetches it, the browser cannot. When
a download from such a site fails in lazyaria, use "Never capture from
<host>", then download it in the browser. The "Capture off" switch also
works, but it is global.

## Supported browsers

| Browser | Status |
|---|---|
| Chromium | tested |
| Helium | tested |
| Chrome, Brave, Vivaldi | not tested; they use the same mechanism |
| Firefox, Zen | tested only with the add-on loaded in a headless browser; the add-on page comes from addons.mozilla.org |

The browser must come from your distribution's packages or an installer.
Flatpak and Snap browsers are not supported: they block native
messaging.

## Check and disconnect

```sh
laria browser status
```

lists each browser with its state and what to do about it: connected,
restart needed, turned off, removed, broken (a file `install` wrote is
missing or points nowhere), not connected, or unsupported (Flatpak and
Snap). Firefox and Zen show "the add-on is not installed yet" until you
add it from the add-on page. To disconnect:

```sh
laria browser uninstall
```

This removes the files `install` wrote, so the browser can no longer
reach lazyaria. To remove the extension itself, remove it on the
browser's extensions page.
