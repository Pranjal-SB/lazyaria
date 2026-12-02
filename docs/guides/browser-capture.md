---
title: Capture downloads from your browser
parent: Guides
nav_order: 6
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
Add the add-on there; no restart is needed. The first time you open the
toolbar popup, Firefox has not yet let the add-on read your sites. The
popup says "Firefox needs your permission to read cookies, so lazyaria
can fetch what your browser may download." Press "Allow lazyaria on all
sites".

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

Downloads that a page starts by submitting a form (POST) stay in the
browser and work there as usual. lazyaria would have to ask the site
again with a plain GET request, which loses the form data, so it does
not take them.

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
