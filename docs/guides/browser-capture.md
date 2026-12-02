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

The job is then added paused, and the toolbar popup and a notification
offer "Start" or "Not now". The default is `never`: the download starts
at once. See [Settings](../reference/settings.md#capture).

If you click the link of a job that failed because the link expired,
lazyaria gives that job the new link and carries on with the part it
already has, as [refresh](refresh-an-expired-link.md) does.

## What the browser sends

For the final link of the download, the extension sends the link, the
page it came from (the referer), the browser's user agent and the
cookies that browser would send to that link. Sites that need a login
or a session then let lazyaria download the file.

lazyaria treats the cookies as secrets: they are masked on the wire,
never written to the log, and deleted from the database when the job
finishes.

One risk is left. If the server of the final link redirects to another
host, aria2 sends the cookies to that host too. Turn capture off for a
site you do not trust to redirect to servers you trust.

## Let the browser download it

- On the toolbar popup, a recent download has "Never capture from
  <host>". From then on, the browser downloads files from that host
  itself.
- The toolbar popup has a switch, "Capture on" or "Capture off", for all
  sites.
- The options page lists the sites you added, each with a "Remove"
  button.

Some things are never captured: downloads in a private (incognito)
window, and downloads that are not an HTTP, HTTPS or FTP link, such as
a `blob:` link. Downloads that a page starts by submitting a form (POST)
are not supported either: lazyaria asks the site again with a plain
request, which usually fails. Turn capture off for such a site.

## One-time links

Some links work once. If lazyaria fetches it, the browser cannot. When
a download from such a site fails in lazyaria, use "Never capture from
<host>" (or the "Capture off" switch), then download it in the
browser.

## Supported browsers

| Browser | Status |
|---|---|
| Chromium | tested |
| Helium | tested |
| Chrome, Brave, Vivaldi, Edge | not tested; they use the same mechanism |
| Firefox, Zen | coming in a later release |

The browser must come from your distribution's packages or an installer.
Flatpak and Snap browsers are not supported: they block native
messaging.

## Check and disconnect

```sh
laria browser status
```

lists each browser with its state: connected, restart needed, turned
off, removed, or not connected, and what to do about it. To disconnect:

```sh
laria browser uninstall
```

This removes the files `install` wrote, so the browser can no longer
reach lazyaria. To remove the extension itself, remove it on the
browser's extensions page.
