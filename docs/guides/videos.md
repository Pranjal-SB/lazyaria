---
title: Download videos
---

# Download videos

lazyaria can download the video on a web page. It asks yt-dlp for the
direct link to the file, then hands that link to aria2, so the download
is queued, paused, resumed and removed like any other.

```sh
laria add --video https://example.com/watch/123
```

```text
added #6 Some video title.mp4
```

## What works

Pages whose video is one plain file. lazyaria picks the quality set by
`video.default` (`1080p` unless you change it; `best`, `720p`, `audio` or
a yt-dlp selector also work).

Without `--video`, lazyaria sends a link to yt-dlp on its own only when
the link has no file extension, the server answers with an HTML page and
yt-dlp is installed. A link yt-dlp has no extractor for is added as it is.
`--video` skips those checks and fails when yt-dlp can't read the page.

## What is refused for now

lazyaria says "this page needs the video module, planned for a later
release" and adds nothing when the page gives:

- a stream that arrives in pieces,
- a playlist,
- audio and video as separate files.

## What you need

- **yt-dlp**, from your package manager or `pipx install yt-dlp`. The
  install script can install it for you. To use a copy that is not on your
  `PATH`, set `video.ytdlp_path`.
- **A JavaScript runtime** for some sites, YouTube among them: Deno 2.3 or
  newer, Node 22 or newer, or QuickJS 2025-04-26 or newer. `video.js_runtime`
  is `auto` by default and picks Deno, then Node, then QuickJS.

Run `laria doctor` to see whether yt-dlp and a runtime were found, where,
and how old yt-dlp is. Sites change often, so keep yt-dlp up to date.

## From your browser

With [browser capture](browser-capture.md) on, right-click a page that
holds a video and pick "Download video with lazyaria", or press
"Download this page's video" in the toolbar popup. The extension sends the
page together with the cookies the browser would send to it, so pages
behind a login work. lazyaria treats those cookies as secrets and deletes
them when the download finishes. Clicking the same page again gives the
existing download a fresh link.

## Settings

`video.default`, `video.ytdlp_path` and `video.js_runtime` are listed in
[Settings](../reference/settings.md#video). All three take effect at once.
See [Change settings](settings.md) for how to set them.

## Your rights

Only download what you have the right to. Some sites forbid downloading
in their terms, and lazyaria does not bypass DRM.
