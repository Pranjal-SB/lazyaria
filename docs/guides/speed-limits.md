---
title: Speed limits
parent: Guides
nav_order: 5
---

# Speed limits

A speed limit keeps a download from taking your whole connection. You can
limit one download, all of them together, or both. A limit takes effect
at once, on downloads that are already running too.

## Sizes

A limit is a size per second. A plain number is bytes. `K`, `M`, `G` and
`T` count in steps of 1024, so `500K` is 500 KiB/s and `2M` is
2 MiB/s. `0` means no limit.

## One download

In the [terminal interface](terminal-interface.md), select the download
and press `l`. The form has a download limit and an upload limit; the
upload limit matters for torrents. Type a size, or leave a field empty
for no limit, and press `enter`.

The limit stays with the download, also after aria2 or the daemon
restarts. Its details show it as `Speed limit 2.0 MiB/s down`. Finished
downloads have no limit to set.

## All downloads

In the terminal interface, press `L`. From the command line, set the
same two settings:

```sh
lazyaria config set limits.global_down 2M
lazyaria config set limits.global_up 500K
```

`lazyaria config reset limits.global_down` removes the limit again. To
keep a limit in the config file instead, put it in the `[limits]` table:

```toml
[limits]
global_down = "2M"
```

The limit for all downloads is shared: two downloads under a 2M limit get
about 2 MiB/s between them. A download with its own limit stays under
both.

All settings are in [Settings](../reference/settings.md).
